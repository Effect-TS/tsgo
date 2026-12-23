use std::sync::LazyLock;

use ets_etscore::{ResolvedEffectPluginOptions, Severity};
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind, Node, NodeFlags, SourceFile, Symbol, SymbolFlags};
use ets_shim::checker::{Checker, ElementFlags, SignatureKind, Type, TypeFlags};
use ets_shim::core::TextRange;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::{
    LazyExpressionFlags, PipingFlow, PipingFlowTransformation, TransformationKind, TypeParser,
    parse_lazy_expression,
};

use crate::*;

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::THIS_NESTED_CALL_STRUCTURE_HAS_A_PIPEABLE_FORM_0_PIPE_REPRESENTS_THE_SAME_CALL_SEQUENCE_IN_PIPE_STYLE_AND_MAY_BE_EASIER_TO_READ_EFFECT_MISSED_PIPEABLE_OPPORTUNITY;

// go: internal/rules/missed_pipeable_opportunity.go:18 MissedPipeableOpportunity d96dffe723cf29e9
// MissedPipeableOpportunity detects nested function call chains that can be converted to .pipe() style.
pub static MISSED_PIPEABLE_OPPORTUNITY: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "missedPipeableOpportunity",
    group: "style",
    description: "Suggests using .pipe() for nested function calls",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let mut min_arg_count = 2;
        let effect_config = ctx.options;
        if effect_config.is_some() {
            min_arg_count = ResolvedEffectPluginOptions::get_pipeable_min_arg_count(effect_config);
        }

        let matches =
            analyze_missed_pipeable_opportunity(ctx.type_parser, ctx.source_file, min_arg_count);
        let mut diags = Vec::with_capacity(matches.len());
        for m in &matches {
            diags.push(ctx.new_diagnostic(
                m.source_file,
                m.location,
                MESSAGE,
                &[],
                &[&m.subject_text],
            ));
        }
        diags
    },
});

// go: internal/rules/missed_pipeable_opportunity.go:49 MissedPipeableOpportunityMatch e6d4b680d26b2785
// MissedPipeableOpportunityMatch holds the parsed result needed by both the diagnostic rule
// and the quick-fix for the missedPipeableOpportunity pattern.
//
// Rust: `flow` is a copy of the flow (Go's pointer into the cached flows).
#[derive(Clone)]
pub struct MissedPipeableOpportunityMatch {
    pub source_file: P<SourceFile>,
    pub location: TextRange,
    // PipeableStartIndex and PipeableEndIndex bound the steps that join the
    // pipe; the steps from PipeableEndIndex up to ReportedCount wrap it.
    pub pipeable_start_index: i64,
    pub pipeable_end_index: i64,
    pub reported_count: i64,
    pub flow: PipingFlow,
    pub node: P<Node>, // The expression replaced by the fix; may be inner to Flow.Node()
    pub subject_text: String,
}

// go: internal/rules/missed_pipeable_opportunity.go:63 AnalyzeMissedPipeableOpportunity 37acda55595bc3d5
// AnalyzeMissedPipeableOpportunity finds all nested call chains that can be converted to .pipe() style.
//
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub fn analyze_missed_pipeable_opportunity(
    tp: &mut TypeParser<'_>,
    sf: P<SourceFile>,
    min_arg_count: i64,
) -> Vec<MissedPipeableOpportunityMatch> {
    let flows = tp.piping_flows(sf, false);

    let mut matches = Vec::new();

    for flow in flows.as_deref().unwrap_or_default() {
        // Skip flows with too few transformations
        if flow.transformations().len() < min_arg_count {
            continue;
        }

        let (reported_count, reported_node) = reportable_transformation_count(tp, flow);
        let Some(reported_node) = reported_node else {
            continue;
        };

        let runs = safely_pipeable_runs(tp, flow);
        for first_pipeable_index in 0..=reported_count {
            let run = runs[first_pipeable_index as usize];
            if run.call_count < min_arg_count
                || !pipe_accepts_steps_at_index(tp, flow, first_pipeable_index, run.length)
            {
                continue;
            }
            if transformation_narrows_input(tp, flow, first_pipeable_index) {
                continue;
            }
            let subject_text = trimmed_node_text(
                Some(sf),
                PipingFlow::transformation_input_node(Some(flow), first_pipeable_index),
            );

            matches.push(MissedPipeableOpportunityMatch {
                source_file: sf,
                location: ets_shim::scanner::get_error_range_for_node(sf, reported_node),
                node: reported_node,
                pipeable_start_index: first_pipeable_index,
                pipeable_end_index: first_pipeable_index + run.length,
                reported_count,
                flow: flow.clone(),
                subject_text,
            });

            // Found and reported a valid segment, move past it (no overlapping diagnostics)
            break;
        }
    }

    matches
}

// go: internal/rules/missed_pipeable_opportunity.go:109 safelyPipeableRun 8da24950a3b99dec
#[derive(Clone, Copy, Default)]
pub(crate) struct SafelyPipeableRun {
    pub(crate) length: i64,
    pub(crate) call_count: i64,
}

// go: internal/rules/missed_pipeable_opportunity.go:114 safelyPipeableRuns c362f73cfdec1e4e
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub(crate) fn safely_pipeable_runs(
    tp: &mut TypeParser<'_>,
    flow: &PipingFlow,
) -> Vec<SafelyPipeableRun> {
    let transformation_count = flow.transformations().len();
    let mut runs = vec![SafelyPipeableRun::default(); transformation_count as usize + 1];
    let mut i = transformation_count - 1;
    while i >= 0 {
        let t = flow.transformations().at(i);
        if t.kind() == TransformationKind::CallWithOptionals
            || !tp.is_safely_pipeable_callee(t.callee())
            || is_overloaded_point_free_call(tp, t)
            || dual_call_changes_when_piped(flow, i)
            || loses_non_empty_array_literal(tp, t)
            || (runs[i as usize + 1].length > 0 && loses_array_element_inference(tp, t))
        {
            i -= 1;
            continue;
        }
        let mut next = runs[i as usize + 1];
        if next.length > 0
            && data_first_arguments_change_when_piped(tp, flow.transformations().at(i + 1))
        {
            next = SafelyPipeableRun::default();
        }
        runs[i as usize] =
            SafelyPipeableRun { length: next.length + 1, call_count: next.call_count };
        if is_nested_call_transformation(t.kind()) {
            runs[i as usize].call_count += 1;
        }
        i -= 1;
    }
    runs
}

// go: internal/rules/missed_pipeable_opportunity.go:138 losesArrayElementInference 4f0b6eb2a36ebeb2
pub(crate) fn loses_array_element_inference(
    tp: &mut TypeParser<'_>,
    step: &PipingFlowTransformation,
) -> bool {
    if step.kind() != TransformationKind::DataFirst {
        return false;
    }
    let Some(out) = step.out_type(tp) else { return false };
    out.flags().intersects(TypeFlags::Union)
        && out.types().iter().any(|&member| {
            tp.array_type(member).is_some_and(|elem| elem.flags().intersects(TypeFlags::Never))
        })
}

// go: internal/rules/missed_pipeable_opportunity.go:160 losesNonEmptyArrayLiteral 1988c0cc36aa0153
// losesNonEmptyArrayLiteral reports whether the dataFirst step t returns a
// non-empty array that its pipe form could widen. In
// `Array.appendAll(self, [0])` and `Array.flatMap(self, (n) => [n])` the
// non-empty data-first overload types the literal as a non-empty tuple, but the
// pipeable overload infers `number[]` from the literal, so the result becomes a
// plain array.
pub(crate) fn loses_non_empty_array_literal(
    tp: &mut TypeParser<'_>,
    t: &PipingFlowTransformation,
) -> bool {
    if t.kind() != TransformationKind::DataFirst {
        return false;
    }
    let out_type = t.out_type(tp);
    if !is_non_empty_array_type(out_type) {
        return false;
    }
    for (_, &arg) in t.args().all() {
        let mut literal = arg;
        if let Some(callback) =
            parse_lazy_expression(Some(arg), LazyExpressionFlags::AllowMultiStatementBlock)
        {
            literal = callback.expression();
        }
        let literal = ets_shim::ast::skip_parentheses(literal);
        if literal.kind() != Kind::ArrayLiteralExpression {
            continue;
        }
        if tp.get_type_at_location(literal).is_some_and(ets_shim::checker::is_tuple_type_exported) {
            return true;
        }
    }
    false
}

// go: internal/rules/missed_pipeable_opportunity.go:182 isNonEmptyArrayType 0cf404ee1ded7fc0
// isNonEmptyArrayType reports whether t is a tuple with a required first
// element and any number of further ones, as in `[A, ...A[]]`.
//
// Rust: Go's `t.TargetTupleType()` is `t.target()` viewed as a tuple type (see `tuple_has_variable_element`).
pub(crate) fn is_non_empty_array_type(t: Option<P<Type>>) -> bool {
    t.is_some_and(|t| {
        ets_shim::checker::is_tuple_type_exported(t)
            && tuple_has_variable_element(t)
            && t.target()
                .expect("tuple type reference without a target")
                .as_tuple_type()
                .element_flags()[0]
                .intersects(ElementFlags::Required)
    })
}

// go: internal/rules/missed_pipeable_opportunity.go:191 isNestedCallTransformation a15ed9ee7deb7233
// isNestedCallTransformation reports whether a step of kind is a call not
// already in a pipe: a unary or curried call, `f(x)` or `Effect.map(f)(x)`, or
// a dual applied to its data first or last, `Effect.map(x, f)` or
// `Layer.effect(Tag, x)`. These are the steps the rule counts.
pub(crate) fn is_nested_call_transformation(kind: TransformationKind) -> bool {
    matches!(
        kind,
        TransformationKind::Call | TransformationKind::DataFirst | TransformationKind::DataLast
    )
}

// go: internal/rules/missed_pipeable_opportunity.go:206 dualCallChangesWhenPiped c3fdce0c2e9a38a4
// dualCallChangesWhenPiped reports whether the dataFirst or dataLast step at
// index would mean something else in a pipe. The pipe form drops explicit type
// arguments, as in `Option.flatMap<A, B>(self, f)`, which the data-first and
// pipeable overloads do not share. A data-last step evaluates its own
// arguments before its input, so `Inner(a(), x())` piped as
// `x().pipe(Inner(a()))` would run x() first; such a step is only piped when
// its arguments have no side effects.
pub(crate) fn dual_call_changes_when_piped(flow: &PipingFlow, index: i64) -> bool {
    let t = flow.transformations().at(index);
    if t.kind() != TransformationKind::DataFirst && t.kind() != TransformationKind::DataLast {
        return false;
    }
    let Some(call) = transformation_call(flow, index) else {
        return true;
    };
    if call.as_call_expression().type_arguments().is_some_and(|list| !list.nodes().is_empty()) {
        return true;
    }
    if t.kind() == TransformationKind::DataLast {
        for (_, &arg) in t.args().all() {
            if !is_side_effect_free(arg) {
                return true;
            }
        }
    }
    false
}

// go: internal/rules/missed_pipeable_opportunity.go:231 dataFirstArgumentsChangeWhenPiped ec8642f5089c8f9b
// dataFirstArgumentsChangeWhenPiped reports whether the dataFirst step t could
// get other arguments when it follows another step in a pipe. In
// `B(A(x, a), b)`, b is evaluated after A runs, but in `x.pipe(A(a), B(b))`
// it is evaluated before, so b() or a variable that A's callback reassigns
// would change. Such a step can only start a pipe, where its arguments keep
// their order.
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub(crate) fn data_first_arguments_change_when_piped(
    tp: &mut TypeParser<'_>,
    t: &PipingFlowTransformation,
) -> bool {
    if t.kind() != TransformationKind::DataFirst {
        return false;
    }
    for (_, &arg) in t.args().all() {
        if !has_fixed_value(tp, arg) {
            return true;
        }
    }
    false
}

// go: internal/rules/missed_pipeable_opportunity.go:247 hasFixedValue 57591de87db5f1b6
// hasFixedValue reports whether evaluating node runs no code of the program
// and gives the same value whenever it runs: a literal, a function expression,
// a name the program cannot reassign or the member of a namespace with such a
// name, or an object literal of these.
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub(crate) fn has_fixed_value(tp: &mut TypeParser<'_>, node: P<Node>) -> bool {
    let node = ets_shim::ast::skip_parentheses(node);
    match node.kind() {
        Kind::StringLiteral
        | Kind::NumericLiteral
        | Kind::BigIntLiteral
        | Kind::NoSubstitutionTemplateLiteral
        | Kind::TrueKeyword
        | Kind::FalseKeyword
        | Kind::NullKeyword
        | Kind::ArrowFunction
        | Kind::FunctionExpression => true,
        Kind::Identifier => {
            let symbol = tp.get_symbol_at_location(node);
            is_fixed_binding(tp.checker(), symbol)
        }
        Kind::PropertyAccessExpression => {
            let access = node.as_property_access_expression();
            if node.flags().intersects(NodeFlags::OptionalChain)
                || !ets_shim::ast::is_entity_name_expression(access.expression())
            {
                return false;
            }
            let symbol = tp.get_symbol_at_location(access.expression());
            let namespace = resolve_aliased_symbol(tp.checker(), symbol);
            if !namespace.is_some_and(|namespace| {
                namespace
                    .flags()
                    .intersects(SymbolFlags::ValueModule | SymbolFlags::NamespaceModule)
            }) {
                return false;
            }
            let member = tp.get_symbol_at_location(access.name());
            is_fixed_binding(tp.checker(), member)
        }
        Kind::ObjectLiteralExpression => {
            for &property in node.as_object_literal_expression().properties().nodes() {
                if property.name().is_some_and(|name| name.kind() == Kind::ComputedPropertyName) {
                    return false;
                }
                match property.kind() {
                    Kind::PropertyAssignment => {
                        if !property
                            .initializer()
                            .is_some_and(|initializer| has_fixed_value(tp, initializer))
                        {
                            return false;
                        }
                    }
                    Kind::ShorthandPropertyAssignment => {
                        let symbol =
                            tp.checker().get_shorthand_assignment_value_symbol(Some(property));
                        if !is_fixed_binding(tp.checker(), symbol) {
                            return false;
                        }
                    }
                    Kind::MethodDeclaration => {}
                    _ => return false,
                }
            }
            true
        }
        _ => false,
    }
}

// go: internal/rules/missed_pipeable_opportunity.go:289 isFixedBinding dfaad8fba27bfa65
// isFixedBinding reports whether symbol, after following imports, is a
// binding TypeScript does not let the program reassign: a const, a function,
// a class, an enum or a namespace.
pub(crate) fn is_fixed_binding(c: &mut Checker, symbol: Option<P<Symbol>>) -> bool {
    let Some(symbol) = resolve_aliased_symbol(c, symbol) else {
        return false;
    };
    if symbol.flags().intersects(
        SymbolFlags::Function | SymbolFlags::Class | SymbolFlags::Enum | SymbolFlags::ValueModule,
    ) {
        return true;
    }
    c.is_constant_variable(symbol)
}

// go: internal/rules/missed_pipeable_opportunity.go:303 isSideEffectFree 935771b54f0339f8
// isSideEffectFree reports whether evaluating node runs no code of the
// program: a name, a property access on one (getters aside), a literal or a
// function expression.
pub(crate) fn is_side_effect_free(node: P<Node>) -> bool {
    match node.kind() {
        Kind::Identifier
        | Kind::ThisKeyword
        | Kind::StringLiteral
        | Kind::NumericLiteral
        | Kind::BigIntLiteral
        | Kind::NoSubstitutionTemplateLiteral
        | Kind::TrueKeyword
        | Kind::FalseKeyword
        | Kind::NullKeyword
        | Kind::ArrowFunction
        | Kind::FunctionExpression => true,
        Kind::PropertyAccessExpression | Kind::ParenthesizedExpression => {
            node.expression().is_some_and(is_side_effect_free)
        }
        _ => false,
    }
}

// go: internal/rules/missed_pipeable_opportunity.go:320 transformationCall 9e8f9210a3f16925
// transformationCall returns the call expression of the step at index when
// its input is one of the call's arguments: a call, dataFirst, dataLast or
// callWithOptionals step. The flow API does not expose a step's call
// expression (see "Known gaps" in docs/agents/piping-flows.md), so it is found
// from its input.
pub(crate) fn transformation_call(flow: &PipingFlow, index: i64) -> Option<P<Node>> {
    let input = PipingFlow::transformation_input_node(Some(flow), index)?;
    let call = ets_shim::ast::walk_up_parenthesized_expressions(input.parent())?;
    if !ets_shim::ast::is_call_expression(call) {
        return None;
    }
    Some(call)
}

// go: internal/rules/missed_pipeable_opportunity.go:339 isOverloadedPointFreeCall 8872732f7ccbd37e
// isOverloadedPointFreeCall reports whether t is a call with no arguments of
// its own to a callee with several call signatures, as in `jsonOf(schema)`.
// The direct call picks the overload that fits its argument, but the pipe form
// passes the callee as a value and TypeScript infers from its last overload,
// so `schema.pipe(jsonOf)` may fail to type-check or widen the result. A call
// with arguments of its own, such as `Effect.map(f)(self)`, is not checked:
// the pipe takes the function that call returns.
//
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub(crate) fn is_overloaded_point_free_call(
    tp: &mut TypeParser<'_>,
    t: &PipingFlowTransformation,
) -> bool {
    if t.kind() != TransformationKind::Call || t.args().len() != 0 {
        return false;
    }
    let Some(callee_type) = tp.get_type_at_location(t.callee()) else {
        return false;
    };
    tp.checker().get_signatures_of_type(callee_type, SignatureKind::Call).len() > 1
}

// go: internal/rules/missed_pipeable_opportunity.go:350 pipeAcceptsStepsAtIndex 1fee96dddcfa3863
// pipeAcceptsStepsAtIndex checks if the type at a given index in a flow has a
// pipe that takes stepCount function arguments (see PipeAcceptsFunctions).
// Index 0 = subject, index > 0 = transformations[index - 1].outType
pub(crate) fn pipe_accepts_steps_at_index(
    tp: &mut TypeParser<'_>,
    flow: &PipingFlow,
    index: i64,
    step_count: i64,
) -> bool {
    if index == 0 {
        if tp.literal_cannot_be_pipeable(flow.subject().node()) {
            return false;
        }
        let Some(subject_type) = flow.subject().out_type(tp) else {
            return false;
        };
        return tp.pipe_accepts_functions(subject_type, step_count);
    }

    let t = flow.transformations().at(index - 1);
    let Some(out_type) = t.out_type(tp) else {
        return false;
    };
    tp.pipe_accepts_functions(out_type, step_count)
}

// go: internal/rules/missed_pipeable_opportunity.go:374 transformationNarrowsInput 75b81ef6ef23d101
// transformationNarrowsInput reports whether the step at index is a call to
// a type predicate or assertion function on a narrowable reference, as in
// `assert(Result.isFailure(result))`. TypeScript narrows only on that direct
// call, so a pipe starting at that step, `result.pipe(Result.isFailure,
// assert)`, would lose the narrowing.
//
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub(crate) fn transformation_narrows_input(
    tp: &mut TypeParser<'_>,
    flow: &PipingFlow,
    index: i64,
) -> bool {
    let Some(input) = PipingFlow::transformation_input_node(Some(flow), index) else {
        return false;
    };
    if !is_narrowable_reference(input) {
        return false;
    }
    let Some(call) = transformation_call(flow, index) else {
        return false;
    };
    let signature = tp.checker().get_resolved_signature_exported(call);
    tp.checker().get_type_predicate_of_signature_exported(signature).is_some()
}

// go: internal/rules/missed_pipeable_opportunity.go:389 isNarrowableReference 411bb879a6ac5f3a
// isNarrowableReference mirrors the binder's isNarrowableReference: the
// expressions that control flow analysis can narrow.
pub(crate) fn is_narrowable_reference(node: P<Node>) -> bool {
    match node.kind() {
        Kind::Identifier | Kind::ThisKeyword | Kind::SuperKeyword | Kind::MetaProperty => true,
        Kind::PropertyAccessExpression
        | Kind::ParenthesizedExpression
        | Kind::NonNullExpression => node.expression().is_some_and(is_narrowable_reference),
        Kind::ElementAccessExpression => {
            let access = node.as_element_access_expression();
            ets_shim::ast::is_string_or_numeric_literal_like(access.argument_expression())
                || ets_shim::ast::is_entity_name_expression(access.argument_expression())
                    && is_narrowable_reference(access.expression())
        }
        Kind::BinaryExpression => {
            let binary = node.as_binary_expression();
            binary.operator_token().kind() == Kind::CommaToken
                && is_narrowable_reference(binary.right())
                || ets_shim::ast::is_assignment_operator(binary.operator_token().kind())
                    && ets_shim::ast::is_left_hand_side_expression(binary.left())
        }
        _ => false,
    }
}

// go: internal/rules/missed_pipeable_opportunity.go:412 reportableTransformationCount 9db8b89b91246414
// reportableTransformationCount returns how many leading transformations of
// the flow may be reported, and the expression they produce. Flows whose
// output is callable are not reported; when that output comes after a
// callWithOptionals step, the flow is cut before that step instead, as it
// cannot join a pipe anyway. It returns a nil node when nothing is reportable.
//
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub(crate) fn reportable_transformation_count(
    tp: &mut TypeParser<'_>,
    flow: &PipingFlow,
) -> (i64, Option<P<Node>>) {
    let mut count = flow.transformations().len();
    let mut node = flow.node();
    while count > 0 {
        let out_type = flow.transformations().at(count - 1).out_type(tp);
        if out_type.is_none_or(|out_type| {
            tp.checker().get_signatures_of_type(out_type, SignatureKind::Call).is_empty()
        }) {
            return (count, Some(node));
        }
        count -= 1;
        while count >= 0
            && flow.transformations().at(count).kind() != TransformationKind::CallWithOptionals
        {
            count -= 1;
        }
        if count < 0 {
            return (0, None);
        }
        let Some(input) = PipingFlow::transformation_input_node(Some(flow), count) else {
            return (0, None);
        };
        node = input;
    }
    (0, None)
}

// go: internal/rules/missed_pipeable_opportunity.go:436 trimmedNodeText fbfa3a4a1c8bc526
// trimmedNodeText extracts the source text of a node, trimmed of leading trivia.
pub(crate) fn trimmed_node_text(sf: Option<P<SourceFile>>, node: Option<P<Node>>) -> String {
    let (Some(node), Some(sf)) = (node, sf) else {
        return String::new();
    };
    let text = sf.text();
    let pos = i64::from(ets_shim::scanner::get_token_pos_of_node(node, sf, false));
    let end = go_end(node);
    if pos >= 0 && end >= pos && end <= text.len() as i64 {
        return ets_go::strings::trim_space(&text[pos as usize..end as usize]).to_string();
    }
    String::new()
}
