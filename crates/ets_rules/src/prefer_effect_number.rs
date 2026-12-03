use std::cell::Cell;
use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{self, Diagnostic, Kind, Node, NodeFlags, SourceFile, SymbolFlags};
use ets_shim::checker::{Type, TypeFlags};
use ets_shim::core::TextRange;
use ets_shim::core::jsnum;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::scanner;
use ets_typeparser::{
    EffectMajorVersion, LazyExpressionFlags, PipingFlow, PipingFlowSubject,
    PipingFlowTransformation, TransformationKind, TypeParser, is_plain_identifier_parameter,
    parse_lazy_expression,
};

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::CONSIDER_0_INSTEAD_OF_1_2_EFFECT_PREFER_EFFECT_NUMBER;

// go: internal/rules/prefer_effect_number.go:18 PreferEffectNumber 06209cf9b24b84c7
pub static PREFER_EFFECT_NUMBER: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "preferEffectNumber",
    group: "effectNative",
    description: "Suggests effect/Number APIs for hand-written numeric code: clamp, round, sums and products, steps, comparators, range checks and safe division",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let source_file = ctx.source_file;
        let matches = analyze_prefer_effect_number(ctx.type_parser, source_file);
        let mut diags = Vec::with_capacity(matches.len());
        for m in &matches {
            let (api, native, caveat) = prefer_effect_number_message_args(ctx.type_parser, m);
            diags.push(ctx.new_diagnostic(
                source_file,
                m.location,
                MESSAGE,
                &[],
                &[api, native, &caveat],
            ));
        }
        diags
    },
});

// go: internal/rules/prefer_effect_number.go:36 PreferEffectNumberShape b46ee4e6631b17eb
// go: internal/rules/prefer_effect_number.go:38 PreferEffectNumberClamp 1da3faf01a372c2a
#[derive(Clone, Copy, PartialEq, Eq, Hash, Debug)]
pub enum PreferEffectNumberShape {
    Clamp,
    Round,
    SumAll,
    MultiplyAll,
    Increment,
    Decrement,
    Order,
    Between,
    Divide,
    UnchangedStep,
    ExtremeMin,
    ExtremeMax,
    Parse,
}

// go: internal/rules/prefer_effect_number.go:54 PreferEffectNumberMatch 314d2020baf2980b
//
// Rust: Go's `*typeparser.PipingFlow` (into the parser's cached flows) is a clone of the flow; Go's nil
// `*PreferEffectNumber*Operands` and `*PreferEffectNumberCallback` are `None`.
#[derive(Clone)]
pub struct PreferEffectNumberMatch {
    pub shape: PreferEffectNumberShape,
    pub location: TextRange,
    pub node: P<Node>,
    pub flow: Option<PipingFlow>,
    pub index: i64,
    pub untyped: bool,

    pub clamp: Option<PreferEffectNumberClampOperands>,
    pub round: Option<PreferEffectNumberRoundOperands>,
    pub callback: Option<PreferEffectNumberCallback>,
    pub between: Option<PreferEffectNumberBetweenOperands>,
    pub divide: Option<PreferEffectNumberDivideOperands>,

    pub reduced_array: Option<P<Node>>,
}

impl PreferEffectNumberMatch {
    /// Rust-only: Go's composite literal with only `Shape` and `Node` set (the other fields are zero).
    fn new(shape: PreferEffectNumberShape, node: P<Node>) -> Self {
        PreferEffectNumberMatch {
            shape,
            location: TextRange::default(),
            node,
            flow: None,
            index: 0,
            untyped: false,
            clamp: None,
            round: None,
            callback: None,
            between: None,
            divide: None,
            reduced_array: None,
        }
    }
}

// go: internal/rules/prefer_effect_number.go:71 PreferEffectNumberClampOperands abb017574c434aa3
#[derive(Clone)]
pub struct PreferEffectNumberClampOperands {
    pub inner_is_max: bool,
    pub inner: [P<Node>; 2],
    pub outer_bound: P<Node>,
    pub outer_bound_is_piped_input: bool,
}

// go: internal/rules/prefer_effect_number.go:78 PreferEffectNumberRoundOperands 83437dee592dfd98
#[derive(Clone)]
pub struct PreferEffectNumberRoundOperands {
    pub value: P<Node>,
    pub value_is_right_factor: bool,
    pub precision: PreferEffectNumberPrecision,
}

// go: internal/rules/prefer_effect_number.go:84 PreferEffectNumberPrecision dc677a3c0a632b97
// Rust: Go's sealed interface (its implementations are marked by `isPreferEffectNumberPrecision`) is an enum.
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum PreferEffectNumberPrecision {
    Constant(PreferEffectNumberConstantPrecision),
    Exponent(PreferEffectNumberExponentPrecision),
}

// go: internal/rules/prefer_effect_number.go:86 PreferEffectNumberConstantPrecision 6752a3fceb6e8212
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub struct PreferEffectNumberConstantPrecision {
    pub digits: i64,
}

// go: internal/rules/prefer_effect_number.go:88 PreferEffectNumberExponentPrecision 1faba5cf088e2e8b
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub struct PreferEffectNumberExponentPrecision {
    pub exponent: P<Node>,
}

// go: internal/rules/prefer_effect_number.go:93 PreferEffectNumberCallback 2efbe4a9eb2afabd
#[derive(Clone, Copy, Default)]
pub struct PreferEffectNumberCallback {
    pub is_step_subject: bool,
    pub arg_index: i64,
    pub descending: bool,
}

// go: internal/rules/prefer_effect_number.go:99 PreferEffectNumberBetweenOperands e0943021b7865d5e
#[derive(Clone)]
pub struct PreferEffectNumberBetweenOperands {
    pub value: P<Node>,
    pub minimum: P<Node>,
    pub maximum: P<Node>,
    pub negated: bool,
}

// go: internal/rules/prefer_effect_number.go:104 PreferEffectNumberDivideOperands bf41eda5a8f125a3
#[derive(Clone)]
pub struct PreferEffectNumberDivideOperands {
    pub dividend: P<Node>,
    pub divisor: P<Node>,
    pub fallback: P<Node>,
}

// go: internal/rules/prefer_effect_number.go:108 AnalyzePreferEffectNumber df9e40b04d7ba7d4
//
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub fn analyze_prefer_effect_number(
    tp: &mut TypeParser<'_>,
    sf: P<SourceFile>,
) -> Vec<PreferEffectNumberMatch> {
    let mut a = PreferEffectNumberAnalyzer { tp, sf, matches: Vec::new() };
    a.analyze_flows();
    a.analyze_expressions();
    a.matches.sort_by_key(|m| m.location.pos());
    a.matches
}

// go: internal/rules/prefer_effect_number.go:116 preferEffectNumberAnalyzer 9c59facb11b1d4b8
//
// Rust: Go's `checker` field is the parser's checker (`tp.checker()`).
pub(crate) struct PreferEffectNumberAnalyzer<'a, 'c> {
    tp: &'a mut TypeParser<'c>,
    sf: P<SourceFile>,
    matches: Vec<PreferEffectNumberMatch>,
}

impl PreferEffectNumberAnalyzer<'_, '_> {
    // go: internal/rules/prefer_effect_number.go:123 preferEffectNumberAnalyzer.add 7186a1cc8ea9bafe
    fn add(&mut self, mut m: PreferEffectNumberMatch) {
        m.location = scanner::get_error_range_for_node(self.sf, m.node);
        self.matches.push(m);
    }

    // go: internal/rules/prefer_effect_number.go:128 preferEffectNumberAnalyzer.analyzeFlows 8b996b24b3d9a9d4
    fn analyze_flows(&mut self) {
        let flows = self.tp.piping_flows(self.sf, true);
        for flow in flows.iter().flat_map(|flows| flows.iter()) {
            for (index, step) in flow.transformations().all() {
                self.match_num_clamp(flow, index, step);
                self.match_arr_reduce(flow, index, step);
                self.match_callbacks(flow, index, step);
            }
            self.match_parse(flow);
        }
    }
}

// go: internal/rules/prefer_effect_number.go:139 nodeApplyingStepsThrough 8800c9be6cb034db
pub(crate) fn node_applying_steps_through(flow: &PipingFlow, index: i64) -> P<Node> {
    if index + 1 < flow.transformations().len()
        && let Some(input) = PipingFlow::transformation_input_node(Some(flow), index + 1)
    {
        return input;
    }
    flow.node()
}

// go: internal/rules/prefer_effect_number.go:148 preferEffectNumberAnalyzer.isNumMinMax 75771c2d26b507d2
// Rust: a free function over the parser, so flow predicates can call it; `(isMax, ok)` is `Option<bool>`.
fn is_num_min_max(tp: &mut TypeParser<'_>, step: &PipingFlowTransformation) -> Option<bool> {
    if step.args().len() != 1 {
        return None;
    }
    if tp.is_node_reference_to_effect_number_module_api(step.callee(), "max") {
        return Some(true);
    }
    if tp.is_node_reference_to_effect_number_module_api(step.callee(), "min") {
        return Some(false);
    }
    None
}

impl PreferEffectNumberAnalyzer<'_, '_> {
    // go: internal/rules/prefer_effect_number.go:161 preferEffectNumberAnalyzer.matchNumClamp 6a6c972f61e0e160
    fn match_num_clamp(&mut self, flow: &PipingFlow, index: i64, step: &PipingFlowTransformation) {
        let Some(outer_is_max) = is_num_min_max(self.tp, step) else {
            return;
        };
        let Some(inner) =
            self.tp.longest_piping_flow_at(ast::skip_parentheses(*step.args().at(0)), true)
        else {
            return;
        };
        let inner_is_max = Cell::new(false);
        if !PipingFlow::matches_exactly(
            Some(&inner),
            self.tp,
            &|_: &mut TypeParser<'_>, _: &PipingFlowSubject| true,
            &[&|tp: &mut TypeParser<'_>, t: &PipingFlowTransformation| {
                let result = is_num_min_max(tp, t);
                inner_is_max.set(result.unwrap_or(false));
                result.is_some_and(|is_max| is_max != outer_is_max)
            }],
        ) {
            return;
        }
        let inner_is_max = inner_is_max.get();
        let (Some(first), Some(second)) = (
            PipingFlow::transformation_input_node(Some(&inner), 0),
            Some(*inner.transformations().at(0).args().at(0)),
        ) else {
            return;
        };
        let operands = [first, second];
        let outer_bound = PipingFlow::transformation_input_node(Some(flow), index);
        if self.is_empty_clamp_range(inner_is_max, operands, outer_bound) {
            return;
        }
        let node = node_applying_steps_through(flow, index);
        let Some(untyped) = self.numeric_operands(&[Some(operands[0]), Some(operands[1])]) else {
            return;
        };
        let input_type = PipingFlow::transformation_input_type(Some(flow), self.tp, index);
        let (bound_ok, bound_untyped) = self.numeric_type(input_type, Some(node));
        if !bound_ok {
            return;
        }
        let mut clamp = PreferEffectNumberClampOperands {
            inner_is_max,
            inner: operands,
            outer_bound: outer_bound.unwrap_or(flow.node()),
            outer_bound_is_piped_input: false,
        };
        if outer_bound.is_none() {
            (clamp.outer_bound, clamp.outer_bound_is_piped_input) = (flow.node(), true);
        }
        self.add(PreferEffectNumberMatch {
            flow: Some(flow.clone()),
            index,
            untyped: untyped || bound_untyped,
            clamp: Some(clamp),
            ..PreferEffectNumberMatch::new(PreferEffectNumberShape::Clamp, node)
        });
    }

    // go: internal/rules/prefer_effect_number.go:209 preferEffectNumberAnalyzer.isEmptyClampRange e39a242543c02bb2
    #[expect(clippy::unused_self, reason = "a method of Go's preferEffectNumberAnalyzer")]
    fn is_empty_clamp_range(
        &self,
        inner_is_max: bool,
        operands: [P<Node>; 2],
        outer_bound: Option<P<Node>>,
    ) -> bool {
        let Some(outer) = numeric_literal_value(outer_bound) else {
            return false;
        };
        let first = numeric_literal_value(Some(operands[0]));
        let second = numeric_literal_value(Some(operands[1]));
        if first.is_some() == second.is_some() {
            return false;
        }
        let inner = second.or(first).expect("exactly one inner operand is a literal");
        let (mut minimum, mut maximum) = (outer, inner);
        if inner_is_max {
            (minimum, maximum) = (inner, outer);
        }
        minimum > maximum
    }

    // go: internal/rules/prefer_effect_number.go:230 preferEffectNumberAnalyzer.matchArrReduce 72c023381a6f6d23
    fn match_arr_reduce(&mut self, flow: &PipingFlow, index: i64, step: &PipingFlowTransformation) {
        if step.args().len() != 2
            || !self.tp.is_node_reference_to_effect_array_module_api(step.callee(), "reduce")
        {
            return;
        }
        let Some((shape, untyped)) =
            self.sum_or_product_reduce(*step.args().at(0), *step.args().at(1))
        else {
            return;
        };
        let node = node_applying_steps_through(flow, index);
        self.add(PreferEffectNumberMatch {
            flow: Some(flow.clone()),
            index,
            untyped: untyped || ast::is_in_js_file(node),
            ..PreferEffectNumberMatch::new(shape, node)
        });
    }

    // go: internal/rules/prefer_effect_number.go:248 preferEffectNumberAnalyzer.sumOrProductReduce ffa5dc1076eceaf0
    // Rust: Go's `(shape, untyped, ok)` is `Option<(shape, untyped)>`.
    #[expect(clippy::float_cmp, reason = "Go compares the float64 values exactly")]
    fn sum_or_product_reduce(
        &mut self,
        start: P<Node>,
        reducer: P<Node>,
    ) -> Option<(PreferEffectNumberShape, bool)> {
        let operator;
        let mut untyped = false;
        let reducer = ast::skip_parentheses(reducer);
        if self.tp.is_node_reference_to_effect_number_module_api(reducer, "sum") {
            operator = Kind::PlusToken;
        } else if self.tp.is_node_reference_to_effect_number_module_api(reducer, "multiply") {
            operator = Kind::AsteriskToken;
        } else {
            let lazy = parse_lazy_expression(reducer, LazyExpressionFlags::None)?;
            if lazy.params().len() != 2 {
                return None;
            }
            let (left, right) = (*lazy.params().at(0), *lazy.params().at(1));
            if !is_plain_callback_parameter(left) || !is_plain_callback_parameter(right) {
                return None;
            }
            let body = ast::skip_parentheses(lazy.expression());
            if body.kind() != Kind::BinaryExpression {
                return None;
            }
            let binary = body.as_binary_expression();
            operator = binary.operator_token().kind();
            if operator != Kind::PlusToken && operator != Kind::AsteriskToken {
                return None;
            }
            let (first, second) =
                (ast::skip_parentheses(binary.left()), ast::skip_parentheses(binary.right()));
            let in_order = self.refers_to_parameter(Some(first), left)
                && self.refers_to_parameter(Some(second), right);
            let swapped = self.refers_to_parameter(Some(first), right)
                && self.refers_to_parameter(Some(second), left);
            if !in_order && !swapped {
                return None;
            }
            for parameter in [left, right] {
                let (ok, is_untyped) = self.numeric_operand(parameter.name());
                if !ok {
                    return None;
                }
                untyped = untyped || is_untyped;
            }
        }
        let value = self.tp.evaluate_constant_number(start, Some(start))?;
        if operator == Kind::PlusToken && value == 0.0 && !value.is_sign_negative() {
            return Some((PreferEffectNumberShape::SumAll, untyped));
        }
        if operator == Kind::AsteriskToken && value == 1.0 {
            return Some((PreferEffectNumberShape::MultiplyAll, untyped));
        }
        None
    }

    // go: internal/rules/prefer_effect_number.go:302 preferEffectNumberAnalyzer.matchCallbacks f2de55e00986cbaf
    fn match_callbacks(&mut self, flow: &PipingFlow, index: i64, step: &PipingFlowTransformation) {
        for (arg_index, &argument) in step.args().all() {
            self.match_callback(
                flow,
                index,
                step,
                PreferEffectNumberCallback { arg_index, ..Default::default() },
                Some(argument),
            );
        }
        if index == 0 && step.kind() == TransformationKind::Call && step.args().len() == 0 {
            self.match_callback(
                flow,
                index,
                step,
                PreferEffectNumberCallback { is_step_subject: true, ..Default::default() },
                flow.subject().node(),
            );
        }
    }

    // go: internal/rules/prefer_effect_number.go:311 preferEffectNumberAnalyzer.matchCallback 67ea50d70b6bae2e
    fn match_callback(
        &mut self,
        flow: &PipingFlow,
        index: i64,
        step: &PipingFlowTransformation,
        mut position: PreferEffectNumberCallback,
        callback: Option<P<Node>>,
    ) {
        let Some(callback) = callback.map(ast::skip_parentheses) else {
            return;
        };
        if callback.kind() != Kind::ArrowFunction && callback.kind() != Kind::FunctionExpression {
            return;
        }
        let Some(lazy) = parse_lazy_expression(callback, LazyExpressionFlags::None) else {
            return;
        };
        let body = ast::skip_parentheses(lazy.expression());
        let parameters = lazy.params();
        let shape = match parameters.len() {
            1 => {
                let parameter = *parameters.at(0);
                if !is_plain_callback_parameter(parameter) {
                    return;
                }
                let Some(step_shape) = self.step_shape(body, parameter) else {
                    return;
                };
                step_shape
            }
            2 => {
                let (left, right) = (*parameters.at(0), *parameters.at(1));
                if !is_plain_callback_parameter(left)
                    || !is_plain_callback_parameter(right)
                    || body.kind() != Kind::BinaryExpression
                    || body.as_binary_expression().operator_token().kind() != Kind::MinusToken
                {
                    return;
                }
                let binary = body.as_binary_expression();
                let (first, second) =
                    (ast::skip_parentheses(binary.left()), ast::skip_parentheses(binary.right()));
                if self.refers_to_parameter(Some(first), left)
                    && self.refers_to_parameter(Some(second), right)
                {
                } else if self.refers_to_parameter(Some(first), right)
                    && self.refers_to_parameter(Some(second), left)
                {
                    position.descending = true;
                } else {
                    return;
                }
                let callee = step.callee();
                if !self.tp.is_native_array_method_reference(callee, "sort")
                    && !self.tp.is_native_array_method_reference(callee, "toSorted")
                    && !self.tp.is_node_reference_to_effect_array_module_api(callee, "sort")
                {
                    return;
                }
                PreferEffectNumberShape::Order
            }
            _ => return,
        };
        let mut untyped = false;
        for (_, &parameter) in parameters.all() {
            let (ok, is_untyped) = self.numeric_operand(parameter.name());
            if !ok {
                return;
            }
            untyped = untyped || is_untyped;
        }
        self.add(PreferEffectNumberMatch {
            flow: Some(flow.clone()),
            index,
            untyped,
            callback: Some(position),
            ..PreferEffectNumberMatch::new(shape, callback)
        });
    }

    // go: internal/rules/prefer_effect_number.go:379 preferEffectNumberAnalyzer.stepShape 6ff183ed921de722
    fn step_shape(&mut self, body: P<Node>, parameter: P<Node>) -> Option<PreferEffectNumberShape> {
        match body.kind() {
            Kind::BinaryExpression => {
                let binary = body.as_binary_expression();
                if !self.refers_to_parameter(Some(ast::skip_parentheses(binary.left())), parameter)
                    || !is_unsigned_numeric_literal(Some(binary.right()), 1.0)
                {
                    return None;
                }
                match binary.operator_token().kind() {
                    Kind::PlusToken => return Some(PreferEffectNumberShape::Increment),
                    Kind::MinusToken | Kind::MinusEqualsToken => {
                        return Some(PreferEffectNumberShape::Decrement);
                    }
                    _ => {}
                }
            }
            Kind::PrefixUnaryExpression => {
                let prefix = body.as_prefix_unary_expression();
                if !self
                    .refers_to_parameter(Some(ast::skip_parentheses(prefix.operand())), parameter)
                {
                    return None;
                }
                match prefix.operator() {
                    Kind::PlusPlusToken => return Some(PreferEffectNumberShape::Increment),
                    Kind::MinusMinusToken => return Some(PreferEffectNumberShape::Decrement),
                    _ => {}
                }
            }
            Kind::PostfixUnaryExpression => {
                let postfix = body.as_postfix_unary_expression();
                if postfix.operator() == Kind::PlusPlusToken
                    && self.refers_to_parameter(
                        Some(ast::skip_parentheses(postfix.operand())),
                        parameter,
                    )
                {
                    return Some(PreferEffectNumberShape::UnchangedStep);
                }
            }
            _ => {}
        }
        None
    }

    // go: internal/rules/prefer_effect_number.go:412 preferEffectNumberAnalyzer.matchParse 98531d38d2cad7ae
    fn match_parse(&mut self, flow: &PipingFlow) {
        let is_conversion =
            |tp: &mut TypeParser<'_>, step: &PipingFlowTransformation| is_conversion(tp, step);
        let is_nan_check =
            |tp: &mut TypeParser<'_>, step: &PipingFlowTransformation| is_nan_check(tp, step);
        let is_parsed_const_subject = |tp: &mut TypeParser<'_>, subject: &PipingFlowSubject| {
            is_parsed_const_subject(tp, subject)
        };
        if PipingFlow::find_transformation_sequences(
            Some(flow),
            self.tp,
            &[&is_conversion, &is_nan_check],
        )
        .is_some_and(|sequences| !sequences.is_empty())
            || PipingFlow::matches_prefix(
                Some(flow),
                self.tp,
                &is_parsed_const_subject,
                &[&is_nan_check],
            )
        {
            self.add(PreferEffectNumberMatch {
                flow: Some(flow.clone()),
                ..PreferEffectNumberMatch::new(PreferEffectNumberShape::Parse, flow.node())
            });
        }
    }
}

// go: internal/rules/prefer_effect_number.go:419 preferEffectNumberAnalyzer.isGlobalFunction 13a917b5b27d8842
// Rust: the analyzer methods that flow predicates call are free functions over the parser.
fn is_global_function(tp: &mut TypeParser<'_>, node: P<Node>, name: &str) -> bool {
    let symbol = tp.get_symbol_at_location(node);
    let global = tp.resolve_to_global_symbol(symbol);
    global.is_some()
        && global == tp.checker().resolve_name_exported(name, None, SymbolFlags::Value, false)
}

// go: internal/rules/prefer_effect_number.go:424 preferEffectNumberAnalyzer.isConversion 96f39a99e11de87c
fn is_conversion(tp: &mut TypeParser<'_>, step: &PipingFlowTransformation) -> bool {
    let callee = step.callee();
    step.args().len() == 0
        && (is_global_function(tp, callee, "Number")
            || is_global_function(tp, callee, "parseFloat")
            || tp.is_node_reference_to_global_member(callee, "Number", "parseFloat"))
}

// go: internal/rules/prefer_effect_number.go:431 preferEffectNumberAnalyzer.isNaNCheck 1bf94c8186253e28
fn is_nan_check(tp: &mut TypeParser<'_>, step: &PipingFlowTransformation) -> bool {
    let callee = step.callee();
    step.args().len() == 0
        && (is_global_function(tp, callee, "isNaN")
            || tp.is_node_reference_to_global_member(callee, "Number", "isNaN"))
}

// go: internal/rules/prefer_effect_number.go:437 preferEffectNumberAnalyzer.isParsedConstSubject 1fcf3ccedd282242
fn is_parsed_const_subject(tp: &mut TypeParser<'_>, subject: &PipingFlowSubject) -> bool {
    let Some(node) = subject.node().map(ast::skip_parentheses) else {
        return false;
    };
    if node.kind() != Kind::Identifier {
        return false;
    }
    let Some(symbol) = tp.get_symbol_at_location(node) else {
        return false;
    };
    let Some(declaration) = symbol.value_declaration() else {
        return false;
    };
    if declaration.kind() != Kind::VariableDeclaration
        || declaration.parent().is_none_or(|parent| {
            parent.kind() != Kind::VariableDeclarationList
                || !parent.flags().intersects(NodeFlags::Const)
        })
    {
        return false;
    }
    let Some(initializer) = declaration.as_variable_declaration().initializer() else {
        return false;
    };
    let Some(conversion) = tp.longest_piping_flow_at(initializer, true) else {
        return false;
    };
    if conversion.transformations().len() == 0 {
        return false;
    }
    is_conversion(tp, conversion.transformations().at(conversion.transformations().len() - 1))
}

impl PreferEffectNumberAnalyzer<'_, '_> {
    // go: internal/rules/prefer_effect_number.go:462 preferEffectNumberAnalyzer.analyzeExpressions ac40e5280971ec3c
    fn analyze_expressions(&mut self) {
        // Rust: Go's recursive `walk` closure is a nested function.
        fn walk(a: &mut PreferEffectNumberAnalyzer<'_, '_>, node: P<Node>) -> bool {
            if ast::is_type_node(node) {
                if ast::is_expression_with_type_arguments_in_class_extends_clause(node) {
                    walk(a, node.expression().unwrap());
                }
                return false;
            }
            match node.kind() {
                Kind::CallExpression => {
                    a.match_math_call(node);
                    a.match_native_reduce(node);
                }
                Kind::BinaryExpression => {
                    a.match_round(node);
                    a.match_between(node);
                }
                Kind::ConditionalExpression => {
                    a.match_divide(node);
                }
                _ => {}
            }
            //ets:ast-walk finds rest-parameter Math.min/Math.max calls, overloaded two-argument native reduce calls, and rounding, range-check and zero-check binary or conditional expressions; none of them become piping-flow steps
            node.for_each_child(&mut |child| walk(a, child));
            false
        }
        let root = self.sf.as_node();
        walk(self, root);
    }

    // go: internal/rules/prefer_effect_number.go:488 preferEffectNumberAnalyzer.mathMinMax 38be7859ad752ccd
    // Rust: Go's `(call, isMax, ok)` is `Option<(call, isMax)>`, the call as its node.
    fn math_min_max(&mut self, node: Option<P<Node>>) -> Option<(P<Node>, bool)> {
        let node = ast::skip_parentheses(node?);
        if node.kind() != Kind::CallExpression {
            return None;
        }
        let call = node.as_call_expression();
        if self.tp.is_node_reference_to_global_member(call.expression(), "Math", "max") {
            return Some((node, true));
        }
        if self.tp.is_node_reference_to_global_member(call.expression(), "Math", "min") {
            return Some((node, false));
        }
        None
    }

    // go: internal/rules/prefer_effect_number.go:503 preferEffectNumberAnalyzer.matchMathCall 4d82ca81e53edadf
    fn match_math_call(&mut self, node: P<Node>) {
        let Some((call, outer_is_max)) = self.math_min_max(Some(node)) else {
            return;
        };
        let arguments = call.as_call_expression().arguments().nodes();
        if arguments.len() == 1 && arguments[0].kind() == Kind::SpreadElement {
            let mut shape = PreferEffectNumberShape::ExtremeMin;
            if outer_is_max {
                shape = PreferEffectNumberShape::ExtremeMax;
            }
            self.add(PreferEffectNumberMatch::new(shape, node));
            return;
        }
        if arguments.len() != 2
            || arguments[0].kind() == Kind::SpreadElement
            || arguments[1].kind() == Kind::SpreadElement
        {
            return;
        }
        let mut inner_index = 0;
        let mut inner: Option<P<Node>> = None;
        for (i, &argument) in arguments.iter().enumerate() {
            let Some((candidate, inner_is_max)) = self.math_min_max(Some(argument)) else {
                continue;
            };
            let candidate_arguments = candidate.as_call_expression().arguments().nodes();
            if inner_is_max == outer_is_max
                || candidate_arguments.len() != 2
                || candidate_arguments[0].kind() == Kind::SpreadElement
                || candidate_arguments[1].kind() == Kind::SpreadElement
            {
                continue;
            }
            if inner.is_some() {
                return;
            }
            (inner_index, inner) = (i, Some(candidate));
        }
        let Some(inner) = inner else {
            return;
        };
        let inner_arguments = inner.as_call_expression().arguments().nodes();
        let operands = [inner_arguments[0], inner_arguments[1]];
        let outer_bound = arguments[1 - inner_index];
        if self.is_empty_clamp_range(!outer_is_max, operands, Some(outer_bound)) {
            return;
        }
        let Some(untyped) =
            self.numeric_operands(&[Some(operands[0]), Some(operands[1]), Some(outer_bound)])
        else {
            return;
        };
        self.add(PreferEffectNumberMatch {
            untyped,
            clamp: Some(PreferEffectNumberClampOperands {
                inner_is_max: !outer_is_max,
                inner: operands,
                outer_bound,
                outer_bound_is_piped_input: false,
            }),
            ..PreferEffectNumberMatch::new(PreferEffectNumberShape::Clamp, node)
        });
    }

    // go: internal/rules/prefer_effect_number.go:553 preferEffectNumberAnalyzer.matchNativeReduce cda721e5a9f2931a
    fn match_native_reduce(&mut self, node: P<Node>) {
        let call = node.as_call_expression();
        if ast::is_optional_chain(node)
            || call.arguments().nodes().len() != 2
            || call.expression().kind() != Kind::PropertyAccessExpression
            || !self.tp.is_native_array_method_reference(call.expression(), "reduce")
        {
            return;
        }
        let arguments = call.arguments().nodes();
        let Some((shape, untyped)) = self.sum_or_product_reduce(arguments[1], arguments[0]) else {
            return;
        };
        self.add(PreferEffectNumberMatch {
            untyped: untyped || ast::is_in_js_file(node),
            reduced_array: call.expression().expression(),
            ..PreferEffectNumberMatch::new(shape, node)
        });
    }

    // go: internal/rules/prefer_effect_number.go:572 preferEffectNumberAnalyzer.matchRound b248688b05d0642e
    fn match_round(&mut self, node: P<Node>) {
        let binary = node.as_binary_expression();
        if binary.operator_token().kind() != Kind::SlashToken {
            return;
        }
        let rounded = self.tp.longest_piping_flow_at(ast::skip_parentheses(binary.left()), true);
        if !PipingFlow::matches_exactly(
            rounded.as_ref(),
            self.tp,
            &|_: &mut TypeParser<'_>, _: &PipingFlowSubject| true,
            &[&|tp: &mut TypeParser<'_>, t: &PipingFlowTransformation| {
                t.args().len() == 0
                    && tp.is_node_reference_to_global_member(t.callee(), "Math", "round")
            }],
        ) {
            return;
        }
        let Some(product) =
            PipingFlow::transformation_input_node(rounded.as_ref(), 0).map(ast::skip_parentheses)
        else {
            return;
        };
        if product.kind() != Kind::BinaryExpression
            || product.as_binary_expression().operator_token().kind() != Kind::AsteriskToken
        {
            return;
        }
        let Some(divisor) = self.power_of_ten(binary.right()) else {
            return;
        };
        let factors = product.as_binary_expression();
        for (value, scale, right) in
            [(factors.left(), factors.right(), false), (factors.right(), factors.left(), true)]
        {
            let Some(scale) = self.power_of_ten(scale) else {
                continue;
            };
            if !self.same_precision(scale, divisor) {
                continue;
            }
            let mut operands = vec![Some(value)];
            if let PreferEffectNumberPrecision::Exponent(exponent) = scale {
                operands.push(Some(exponent.exponent));
            }
            let Some(untyped) = self.numeric_operands(&operands) else {
                return;
            };
            self.add(PreferEffectNumberMatch {
                untyped,
                round: Some(PreferEffectNumberRoundOperands {
                    value,
                    value_is_right_factor: right,
                    precision: scale,
                }),
                ..PreferEffectNumberMatch::new(PreferEffectNumberShape::Round, node)
            });
            return;
        }
    }

    // go: internal/rules/prefer_effect_number.go:618 preferEffectNumberAnalyzer.powerOfTen b7d6107e2a544069
    #[expect(clippy::float_cmp, reason = "Go compares the float64 values exactly")]
    fn power_of_ten(&mut self, node: P<Node>) -> Option<PreferEffectNumberPrecision> {
        let node = ast::skip_parentheses(node);
        let mut exponent: Option<P<Node>> = None;
        if node.kind() == Kind::BinaryExpression
            && node.as_binary_expression().operator_token().kind() == Kind::AsteriskAsteriskToken
        {
            if self.is_constant_ten(node.as_binary_expression().left()) {
                exponent = Some(node.as_binary_expression().right());
            }
        } else if node.kind() == Kind::CallExpression {
            let call = node.as_call_expression();
            let arguments = call.arguments().nodes();
            if arguments.len() == 2
                && self.tp.is_node_reference_to_global_member(call.expression(), "Math", "pow")
                && arguments[1].kind() != Kind::SpreadElement
                && self.is_constant_ten(arguments[0])
            {
                exponent = Some(arguments[1]);
            }
        }
        if let Some(exponent) = exponent {
            if let Some(value) = self.tp.evaluate_constant_number(exponent, Some(exponent)) {
                if (1.0..=22.0).contains(&value) && value == value.trunc() {
                    return Some(PreferEffectNumberPrecision::Constant(
                        PreferEffectNumberConstantPrecision { digits: value as i64 },
                    ));
                }
                return None;
            }
            return Some(PreferEffectNumberPrecision::Exponent(
                PreferEffectNumberExponentPrecision { exponent: ast::skip_parentheses(exponent) },
            ));
        }
        let value = self.tp.evaluate_constant_number(node, Some(node))?;
        let mut power = 10.0;
        for n in 1..=22 {
            if value == power {
                return Some(PreferEffectNumberPrecision::Constant(
                    PreferEffectNumberConstantPrecision { digits: n },
                ));
            }
            power *= 10.0;
        }
        None
    }

    // go: internal/rules/prefer_effect_number.go:656 preferEffectNumberAnalyzer.isConstantTen 54d1ec7f773f91d7
    #[expect(clippy::float_cmp, reason = "Go compares the float64 values exactly")]
    fn is_constant_ten(&mut self, node: P<Node>) -> bool {
        self.tp.evaluate_constant_number(node, Some(node)).is_some_and(|value| value == 10.0)
    }

    // go: internal/rules/prefer_effect_number.go:661 preferEffectNumberAnalyzer.samePrecision 450f2de5a23ccda7
    fn same_precision(
        &mut self,
        left: PreferEffectNumberPrecision,
        right: PreferEffectNumberPrecision,
    ) -> bool {
        if let (
            PreferEffectNumberPrecision::Exponent(left_exponent),
            PreferEffectNumberPrecision::Exponent(right_exponent),
        ) = (left, right)
        {
            return self
                .same_expression(Some(left_exponent.exponent), Some(right_exponent.exponent));
        }
        left == right
    }
}

// go: internal/rules/prefer_effect_number.go:670 rangeComparison 24254fe51d725927
#[derive(Clone, Copy)]
pub(crate) struct RangeComparison {
    low: P<Node>,
    high: P<Node>,
}

// go: internal/rules/prefer_effect_number.go:674 normalizedComparison ee3cd972f8d9fb83
pub(crate) fn normalized_comparison(node: P<Node>, inclusive: bool) -> Option<RangeComparison> {
    let node = ast::skip_parentheses(node);
    if node.kind() != Kind::BinaryExpression {
        return None;
    }
    let binary = node.as_binary_expression();
    let (mut less_than, mut greater_than) = (Kind::LessThanToken, Kind::GreaterThanToken);
    if inclusive {
        (less_than, greater_than) = (Kind::LessThanEqualsToken, Kind::GreaterThanEqualsToken);
    }
    let operator = binary.operator_token().kind();
    if operator == less_than {
        return Some(RangeComparison { low: binary.left(), high: binary.right() });
    }
    if operator == greater_than {
        return Some(RangeComparison { low: binary.right(), high: binary.left() });
    }
    None
}

impl PreferEffectNumberAnalyzer<'_, '_> {
    // go: internal/rules/prefer_effect_number.go:693 preferEffectNumberAnalyzer.matchBetween 86528e2b83f6ac70
    fn match_between(&mut self, node: P<Node>) {
        let binary = node.as_binary_expression();
        let negated = match binary.operator_token().kind() {
            Kind::AmpersandAmpersandToken => false,
            Kind::BarBarToken => true,
            _ => return,
        };
        let Some(first) = normalized_comparison(binary.left(), !negated) else {
            return;
        };
        let Some(second) = normalized_comparison(binary.right(), !negated) else {
            return;
        };
        let (value, minimum, maximum);
        if negated {
            if self.same_expression(Some(first.low), Some(second.high)) {
                (value, minimum, maximum) = (first.low, first.high, second.low);
            } else if self.same_expression(Some(second.low), Some(first.high)) {
                (value, minimum, maximum) = (second.low, second.high, first.low);
            } else {
                return;
            }
        } else if self.same_expression(Some(first.high), Some(second.low)) {
            (value, minimum, maximum) = (first.high, first.low, second.high);
        } else if self.same_expression(Some(second.high), Some(first.low)) {
            (value, minimum, maximum) = (second.high, second.low, first.high);
        } else {
            return;
        }
        let Some(untyped) = self.numeric_operands(&[Some(value), Some(minimum), Some(maximum)])
        else {
            return;
        };
        self.add(PreferEffectNumberMatch {
            untyped,
            between: Some(PreferEffectNumberBetweenOperands { value, minimum, maximum, negated }),
            ..PreferEffectNumberMatch::new(PreferEffectNumberShape::Between, node)
        });
    }

    // go: internal/rules/prefer_effect_number.go:743 preferEffectNumberAnalyzer.matchDivide d2c942c172236559
    fn match_divide(&mut self, node: P<Node>) {
        let conditional = node.as_conditional_expression();
        let condition = ast::skip_parentheses(conditional.condition());
        if condition.kind() != Kind::BinaryExpression {
            return;
        }
        let check = condition.as_binary_expression();
        let (division, fallback) = match check.operator_token().kind() {
            Kind::EqualsEqualsEqualsToken => (conditional.when_false(), conditional.when_true()),
            Kind::ExclamationEqualsEqualsToken => {
                (conditional.when_true(), conditional.when_false())
            }
            _ => return,
        };
        let divisor = if is_unsigned_numeric_literal(Some(check.right()), 0.0) {
            check.left()
        } else if is_unsigned_numeric_literal(Some(check.left()), 0.0) {
            check.right()
        } else {
            return;
        };
        let division = ast::skip_parentheses(division);
        if division.kind() != Kind::BinaryExpression
            || division.as_binary_expression().operator_token().kind() != Kind::SlashToken
            || !self.same_expression(Some(division.as_binary_expression().right()), Some(divisor))
        {
            return;
        }
        let dividend = division.as_binary_expression().left();
        let Some(untyped) = self.numeric_operands(&[Some(dividend), Some(divisor)]) else {
            return;
        };
        self.add(PreferEffectNumberMatch {
            untyped,
            divide: Some(PreferEffectNumberDivideOperands { dividend, divisor, fallback }),
            ..PreferEffectNumberMatch::new(PreferEffectNumberShape::Divide, node)
        });
    }

    // go: internal/rules/prefer_effect_number.go:786 preferEffectNumberAnalyzer.numericOperand 307f3b8821935fc3
    fn numeric_operand(&mut self, node: Option<P<Node>>) -> (bool, bool) {
        let Some(node) = node else {
            return (false, false);
        };
        if ast::is_in_js_file(node) {
            return (true, true);
        }
        let t = self.tp.get_type_at_location(node);
        self.numeric_type(t, Some(node))
    }

    // go: internal/rules/prefer_effect_number.go:796 preferEffectNumberAnalyzer.numericType eee3a74c7127a8d7
    #[expect(clippy::unused_self, reason = "a method of Go's preferEffectNumberAnalyzer")]
    fn numeric_type(&self, t: Option<P<Type>>, location: Option<P<Node>>) -> (bool, bool) {
        if location.is_some_and(ast::is_in_js_file) {
            return (true, true);
        }
        let Some(t) = t else {
            return (false, false);
        };
        if t.flags().intersects(TypeFlags::Any) {
            return (true, true);
        }
        (is_number_like_type(t), false)
    }

    // go: internal/rules/prefer_effect_number.go:809 preferEffectNumberAnalyzer.numericOperands 0f0ad61693e525c6
    // Rust: Go's `(untyped, ok)` is `Option<untyped>`.
    fn numeric_operands(&mut self, operands: &[Option<P<Node>>]) -> Option<bool> {
        let mut untyped = false;
        for &operand in operands {
            let (operand_ok, operand_untyped) = self.numeric_operand(operand);
            if !operand_ok {
                return None;
            }
            untyped = untyped || operand_untyped;
        }
        Some(untyped)
    }
}

// go: internal/rules/prefer_effect_number.go:820 isNumberLikeType bf791d7138c8fd31
pub(crate) fn is_number_like_type(t: P<Type>) -> bool {
    if t.flags().intersects(TypeFlags::NumberLike) {
        return true;
    }
    if t.flags().intersects(TypeFlags::Union) {
        for member in t.types() {
            if !member.flags().intersects(TypeFlags::NumberLike) {
                return false;
            }
        }
        return !t.types().is_empty();
    }
    false
}

// go: internal/rules/prefer_effect_number.go:835 isPlainCallbackParameter 5d6fc0644ef378a7
pub(crate) fn is_plain_callback_parameter(parameter: P<Node>) -> bool {
    is_plain_identifier_parameter(parameter)
        && !ast::is_this_parameter(parameter)
        && parameter.as_parameter_declaration().question_token().is_none()
}

impl PreferEffectNumberAnalyzer<'_, '_> {
    // go: internal/rules/prefer_effect_number.go:840 preferEffectNumberAnalyzer.refersToParameter f1d3ef49b3669fea
    fn refers_to_parameter(&mut self, node: Option<P<Node>>, parameter: P<Node>) -> bool {
        let Some(node) = node else {
            return false;
        };
        if node.kind() != Kind::Identifier {
            return false;
        }
        let symbol = self.tp.get_symbol_at_location(node);
        symbol.is_some() && symbol == parameter.symbol()
    }

    // go: internal/rules/prefer_effect_number.go:848 preferEffectNumberAnalyzer.sameExpression be96f12db3e42250
    #[expect(clippy::float_cmp, reason = "Go compares the float64 values exactly")]
    fn same_expression(&mut self, left: Option<P<Node>>, right: Option<P<Node>>) -> bool {
        let (Some(left), Some(right)) =
            (left.map(ast::skip_parentheses), right.map(ast::skip_parentheses))
        else {
            return false;
        };
        if left.kind() != right.kind() {
            return false;
        }
        match left.kind() {
            Kind::Identifier => {
                let (left_symbol, right_symbol) =
                    (self.tp.get_symbol_at_location(left), self.tp.get_symbol_at_location(right));
                left_symbol.is_some() && left_symbol == right_symbol
            }
            Kind::ThisKeyword => true,
            Kind::NumericLiteral => {
                let left_value = numeric_literal_value(Some(left));
                let right_value = numeric_literal_value(Some(right));
                matches!((left_value, right_value), (Some(l), Some(r)) if l == r)
            }
            Kind::PropertyAccessExpression => {
                let (left_access, right_access) =
                    (left.as_property_access_expression(), right.as_property_access_expression());
                left_access.question_dot_token().is_none()
                    == right_access.question_dot_token().is_none()
                    && left_access.name().text() == right_access.name().text()
                    && self.same_expression(
                        Some(left_access.expression()),
                        Some(right_access.expression()),
                    )
            }
            Kind::ElementAccessExpression => {
                let (left_access, right_access) =
                    (left.as_element_access_expression(), right.as_element_access_expression());
                left_access.question_dot_token().is_none()
                    == right_access.question_dot_token().is_none()
                    && self.same_expression(
                        Some(left_access.expression()),
                        Some(right_access.expression()),
                    )
                    && self.same_expression(
                        Some(left_access.argument_expression()),
                        Some(right_access.argument_expression()),
                    )
            }
            Kind::CallExpression => {
                let (left_call, right_call) =
                    (left.as_call_expression(), right.as_call_expression());
                let (left_arguments, right_arguments) =
                    (left_call.arguments().nodes(), right_call.arguments().nodes());
                if left_call.question_dot_token().is_none()
                    != right_call.question_dot_token().is_none()
                    || left_call.type_arguments().is_some()
                    || right_call.type_arguments().is_some()
                    || left_arguments.len() != right_arguments.len()
                    || !self.same_expression(
                        Some(left_call.expression()),
                        Some(right_call.expression()),
                    )
                {
                    return false;
                }
                for i in 0..left_arguments.len() {
                    if !self.same_expression(Some(left_arguments[i]), Some(right_arguments[i])) {
                        return false;
                    }
                }
                true
            }
            Kind::BinaryExpression => {
                let (left_binary, right_binary) =
                    (left.as_binary_expression(), right.as_binary_expression());
                left_binary.operator_token().kind() == right_binary.operator_token().kind()
                    && self.same_expression(Some(left_binary.left()), Some(right_binary.left()))
                    && self.same_expression(Some(left_binary.right()), Some(right_binary.right()))
            }
            Kind::PrefixUnaryExpression => {
                let (left_prefix, right_prefix) =
                    (left.as_prefix_unary_expression(), right.as_prefix_unary_expression());
                left_prefix.operator() == right_prefix.operator()
                    && self
                        .same_expression(Some(left_prefix.operand()), Some(right_prefix.operand()))
            }
            _ => false,
        }
    }
}

// go: internal/rules/prefer_effect_number.go:895 numericLiteralValue 5680a860c2f1c6d8
// Rust: Go's `(value, ok)` is `Option<value>`.
pub(crate) fn numeric_literal_value(node: Option<P<Node>>) -> Option<f64> {
    let mut node = ast::skip_parentheses(node?);
    let mut sign = 1.0;
    if node.kind() == Kind::PrefixUnaryExpression
        && node.as_prefix_unary_expression().operator() == Kind::MinusToken
    {
        sign = -1.0;
        node = ast::skip_parentheses(node.as_prefix_unary_expression().operand());
    }
    if node.kind() != Kind::NumericLiteral {
        return None;
    }
    let value = parse_numeric_literal(node.text())?;
    Some(sign * value)
}

// go: internal/rules/prefer_effect_number.go:912 parseNumericLiteral 758896789fc8c2a8
// Rust: Go's `(value, ok)` is `Option<value>`; Go's callers only read the value when it is ok.
pub(crate) fn parse_numeric_literal(text: &str) -> Option<f64> {
    let value = jsnum::from_string(text).0;
    if value.is_nan() {
        return None;
    }
    Some(value)
}

// go: internal/rules/prefer_effect_number.go:917 IsSignedNumericLiteral 620924b852d4ccdc
pub fn is_signed_numeric_literal(node: Option<P<Node>>) -> bool {
    numeric_literal_value(node).is_some()
}

// go: internal/rules/prefer_effect_number.go:922 isUnsignedNumericLiteral 618c9c8d08892666
#[expect(clippy::float_cmp, reason = "Go compares the float64 values exactly")]
pub(crate) fn is_unsigned_numeric_literal(node: Option<P<Node>>, want: f64) -> bool {
    let Some(node) = node.map(ast::skip_parentheses) else {
        return false;
    };
    if node.kind() != Kind::NumericLiteral {
        return false;
    }
    parse_numeric_literal(node.text()).is_some_and(|value| value == want)
}

// go: internal/rules/prefer_effect_number.go:931 preferEffectNumberMessageArgs bbe41aabe2eb9296
pub(crate) fn prefer_effect_number_message_args(
    tp: &mut TypeParser<'_>,
    m: &PreferEffectNumberMatch,
) -> (&'static str, &'static str, String) {
    let (api, native, caveat): (&'static str, &'static str, &'static str) = match m.shape {
        PreferEffectNumberShape::Clamp => (
            "effect/Number.clamp",
            "nested min and max calls",
            "It takes the value and a { minimum, maximum } range; a NaN value is clamped to the minimum, while nested Math.min and Math.max return NaN.",
        ),
        PreferEffectNumberShape::Round => (
            "effect/Number.round",
            "Math.round(x * 10 ** n) / 10 ** n",
            "It scales by 10 ** precision the same way.",
        ),
        PreferEffectNumberShape::SumAll => {
            ("effect/Number.sumAll", "a reduce that adds from 0", "Same result for numbers.")
        }
        PreferEffectNumberShape::MultiplyAll => (
            "effect/Number.multiplyAll",
            "a reduce that multiplies from 1",
            "It returns 0 at the first 0, so a later NaN is ignored.",
        ),
        PreferEffectNumberShape::Increment => {
            ("effect/Number.increment", "a callback that adds 1", "Same result for numbers.")
        }
        PreferEffectNumberShape::Decrement => {
            ("effect/Number.decrement", "a callback that subtracts 1", "Same result for numbers.")
        }
        PreferEffectNumberShape::Order => {
            let mut flip = "Order.flip";
            if tp.supported_effect_version() == EffectMajorVersion::V3 {
                flip = "Order.reverse";
            }
            return (
                "effect/Number.Order",
                "a subtraction comparator",
                "Wrap it in ".to_string() + flip + " for descending order.",
            );
        }
        PreferEffectNumberShape::Between => (
            "effect/Number.between",
            "a range check",
            "A NaN minimum counts as satisfied, while a comparison with NaN is false.",
        ),
        PreferEffectNumberShape::Divide => (
            "effect/Number.divide",
            "a zero check before a division",
            "It returns an Option, None for a 0 divisor; Option.getOrElse supplies the fallback.",
        ),
        PreferEffectNumberShape::UnchangedStep => (
            "effect/Number.increment",
            "a callback returning n++",
            "n++ returns n before the increment, so the callback returns its input unchanged.",
        ),
        PreferEffectNumberShape::ExtremeMax => (
            "effect/Array.max with effect/Number.Order",
            "Math.max(...values)",
            "Spreading a large array can exceed the argument limit, and an empty array gives -Infinity.",
        ),
        PreferEffectNumberShape::ExtremeMin => (
            "effect/Array.min with effect/Number.Order",
            "Math.min(...values)",
            "Spreading a large array can exceed the argument limit, and an empty array gives Infinity.",
        ),
        PreferEffectNumberShape::Parse => (
            "effect/Number.parse",
            "a Number() or parseFloat conversion checked with isNaN",
            "It returns an Option, with None replacing NaN.",
        ),
    };
    (api, native, caveat.to_string())
}
