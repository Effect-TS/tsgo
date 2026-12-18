use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{self, Diagnostic, Kind, Node, SourceFile};
use ets_shim::checker::{ContextFlags, TypeFlags};
use ets_shim::core::TextRange;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::{
    LazyExpressionFlags, PipingFlowTransformation, TransformationKind, TypeParser,
};

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::X_0_EXPRESSES_THIS_OPTION_MATCH_MORE_DIRECTLY_SINCE_ITS_HANDLERS_ONLY_UNWRAP_THE_OPTION_OR_CONVERT_IT_TO_AN_ARRAY_EFFECT_OPTION_MATCH_TO_COMBINATOR;

// go: internal/rules/option_match_to_combinator.go:14 OptionMatchToCombinator 81be8046c2ac88b3
pub static OPTION_MATCH_TO_COMBINATOR: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "optionMatchToCombinator",
    group: "style",
    description: "Suggests Option.getOrNull, Option.getOrUndefined, Option.getOrElse or Option.toArray when Option.match only unwraps the Option or converts it to an array",
    default_severity: Severity::Suggestion,
    supported_effect: vec!["v3", "v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let source_file = ctx.source_file;
        let matches = analyze_option_match_to_combinator(ctx.type_parser, Some(source_file));
        let mut diagnostics = Vec::with_capacity(matches.len());
        for m in &matches {
            let combinator = format!("Option.{}", m.combinator.as_str());
            diagnostics.push(ctx.new_diagnostic(
                m.source_file,
                m.location,
                MESSAGE,
                &[],
                &[&combinator],
            ));
        }
        diagnostics
    },
});

// go: internal/rules/option_match_to_combinator.go:39 OptionCombinator 628318a0670458e8
// go: internal/rules/option_match_to_combinator.go:41 OptionCombinatorGetOrNull 58718619e0c0743b
//
// Rust: Go's `string` type with its four constants, the only values it takes; `as_str` is Go's `string(c)`.
#[derive(Clone, Copy, PartialEq, Eq, Hash, Debug)]
pub enum OptionCombinator {
    GetOrNull,
    GetOrUndefined,
    GetOrElse,
    ToArray,
}

impl OptionCombinator {
    /// Rust-only: Go's `string(c)` of the constant.
    pub fn as_str(self) -> &'static str {
        match self {
            OptionCombinator::GetOrNull => "getOrNull",
            OptionCombinator::GetOrUndefined => "getOrUndefined",
            OptionCombinator::GetOrElse => "getOrElse",
            OptionCombinator::ToArray => "toArray",
        }
    }
}

// go: internal/rules/option_match_to_combinator.go:48 OptionMatchToCombinatorMatch 1106ab2e25b0967b
//
// Rust: Go's `*typeparser.PipingFlowTransformation` points at a copy of the flow's transformation and is never
// nil; the match owns that copy.
#[derive(Clone)]
pub struct OptionMatchToCombinatorMatch {
    pub source_file: P<SourceFile>,
    pub location: TextRange,
    pub transformation: PipingFlowTransformation,
    pub combinator: OptionCombinator,
    pub on_none: P<Node>,
}

// go: internal/rules/option_match_to_combinator.go:56 AnalyzeOptionMatchToCombinator 7ab43902ee35b4d4
//
// Rust: Go's checker argument is unused and dropped; the parser is never nil.
pub fn analyze_option_match_to_combinator(
    tp: &mut TypeParser<'_>,
    sf: Option<P<SourceFile>>,
) -> Vec<OptionMatchToCombinatorMatch> {
    let Some(sf) = sf else {
        return Vec::new();
    };

    let mut matches = Vec::new();
    let flows = tp.piping_flows(sf, true);
    for flow in flows.as_deref().unwrap_or_default() {
        for (index, _) in flow.transformations().all() {
            let transformation = flow.transformations().at(index);
            if transformation.args().len() != 1
                || crate::has_explicit_type_arguments(Some(transformation))
                || !tp
                    .is_node_reference_to_effect_option_module_api(transformation.callee(), "match")
            {
                continue;
            }

            let handlers = *transformation.args().at(0);
            if !has_only_two_property_assignments(handlers) {
                continue;
            }
            let on_none = ets_typeparser::object_literal_property_initializer(handlers, "onNone");
            let on_some = ets_typeparser::object_literal_property_initializer(handlers, "onSome");
            let (Some(on_none), Some(on_some)) = (on_none, on_some) else {
                continue;
            };

            let combinator = if crate::is_identity_callback(tp, on_some) {
                if is_null_thunk(tp, on_none) {
                    OptionCombinator::GetOrNull
                } else if is_undefined_thunk(tp, on_none) {
                    OptionCombinator::GetOrUndefined
                } else {
                    // Option.getOrElse infers the onNone result again: its data-last
                    // form does not see the contextual type of the result at all, and
                    // the data-first form infers through another signature. A
                    // contextual type may have shaped the onNone result (a tuple, a
                    // literal, a discriminated object), so only results without one
                    // are rewritten.
                    if option_match_result_may_be_contextually_typed(tp, transformation) {
                        continue;
                    }
                    OptionCombinator::GetOrElse
                }
            } else if is_to_array_handlers(tp, on_none, on_some) {
                OptionCombinator::ToArray
            } else {
                continue;
            };

            // A curried Option.match cannot infer the element type for an
            // unannotated callback, so its result is unknown and the combinator
            // would change it. The other spellings infer the element type from
            // the subject, so an unknown parameter there is the element type.
            if transformation.kind() == TransformationKind::Call {
                let callback = ast::skip_parentheses(on_some);
                if callback.kind() == Kind::ArrowFunction
                    || callback.kind() == Kind::FunctionExpression
                {
                    let parameter_type = tp.get_type_at_location(callback.parameters()[0].name());
                    if parameter_type.is_none_or(|parameter_type| {
                        parameter_type.flags().intersects(TypeFlags::AnyOrUnknown)
                    }) {
                        continue;
                    }
                }
            }

            matches.push(OptionMatchToCombinatorMatch {
                source_file: sf,
                location: ets_shim::scanner::get_error_range_for_node(sf, transformation.callee()),
                transformation: transformation.clone(),
                combinator,
                on_none,
            });
        }
    }
    matches
}

// go: internal/rules/option_match_to_combinator.go:131 optionMatchResultMayBeContextuallyTyped 6e60830f34435f25
pub(crate) fn option_match_result_may_be_contextually_typed(
    tp: &mut TypeParser<'_>,
    transformation: &PipingFlowTransformation,
) -> bool {
    let Some(result) = option_match_result_call(transformation) else {
        return true;
    };
    tp.get_contextual_type(result, ContextFlags::None).is_some()
}

// go: internal/rules/option_match_to_combinator.go:136 optionMatchResultCall 886f44c1b4825f74
pub(crate) fn option_match_result_call(
    transformation: &PipingFlowTransformation,
) -> Option<P<Node>> {
    let call = call_expression_of_callee(Some(transformation.callee()))?;
    match transformation.kind() {
        TransformationKind::DataFirst => Some(call),
        TransformationKind::Call => call_expression_of_callee(Some(call)),
        TransformationKind::Pipe | TransformationKind::Pipeable => {
            let argument = ast::walk_up_parenthesized_expressions(call)?;
            let pipe_call = argument.parent()?;
            if pipe_call.kind() != Kind::CallExpression {
                return None;
            }
            let pipe = pipe_call.as_call_expression();
            let arguments = pipe.arguments.nodes();
            if !pipe_call.type_arguments().is_empty()
                || arguments.is_empty()
                || arguments[arguments.len() - 1] != argument
            {
                return None;
            }
            Some(pipe_call)
        }
        _ => None,
    }
}

// go: internal/rules/option_match_to_combinator.go:163 callExpressionOfCallee 324da23e3524005f
pub(crate) fn call_expression_of_callee(callee: Option<P<Node>>) -> Option<P<Node>> {
    let callee = ast::walk_up_parenthesized_expressions(callee?)?;
    let call = callee.parent()?;
    if call.kind() != Kind::CallExpression || call.as_call_expression().expression != callee {
        return None;
    }
    Some(call)
}

// go: internal/rules/option_match_to_combinator.go:175 isToArrayHandlers b44cda5a1405d4cf
pub(crate) fn is_to_array_handlers(
    tp: &mut TypeParser<'_>,
    on_none: P<Node>,
    on_some: P<Node>,
) -> bool {
    let Some(some_literal) = singleton_callback_array_literal(tp, on_some) else {
        return false;
    };
    let Some(none_literal) = empty_array_thunk_literal(on_none) else {
        return false;
    };
    // A tuple contextual type types `[]` and `[x]` as tuples, while
    // Option.toArray always returns an array.
    is_array_typed(tp, none_literal) && is_array_typed(tp, some_literal)
}

// go: internal/rules/option_match_to_combinator.go:189 isArrayTyped 55f7a814b53eed56
pub(crate) fn is_array_typed(tp: &mut TypeParser<'_>, literal: P<Node>) -> bool {
    let literal_type = tp.get_type_at_location(literal);
    literal_type
        .is_some_and(|literal_type| !ets_shim::checker::is_tuple_type_exported(literal_type))
}

// go: internal/rules/option_match_to_combinator.go:194 hasOnlyTwoPropertyAssignments 580e97d0403562a9
pub(crate) fn has_only_two_property_assignments(node: P<Node>) -> bool {
    let node = ast::skip_parentheses(node);
    if node.kind() != Kind::ObjectLiteralExpression {
        return false;
    }
    let properties = node.as_object_literal_expression().properties.nodes();
    if properties.len() != 2 {
        return false;
    }
    for property in properties {
        if property.kind() != Kind::PropertyAssignment
            || property.name().is_none_or(|name| name.kind() == Kind::ComputedPropertyName)
        {
            return false;
        }
    }
    true
}

// go: internal/rules/option_match_to_combinator.go:211 isNullThunk ed5d2999db8f1f43
pub(crate) fn is_null_thunk(tp: &mut TypeParser<'_>, node: P<Node>) -> bool {
    if tp.is_node_direct_reference_to_effect_function_module_api(
        ast::skip_parentheses(node),
        "constNull",
    ) {
        return true;
    }
    let lazy = ets_typeparser::parse_lazy_expression(node, LazyExpressionFlags::Thunk);
    lazy.is_some_and(|lazy| {
        lazy.node().type_node().is_none()
            && ast::skip_parentheses(lazy.expression()).kind() == Kind::NullKeyword
    })
}

// go: internal/rules/option_match_to_combinator.go:219 isUndefinedThunk c6d2ff255bf4c00d
pub(crate) fn is_undefined_thunk(tp: &mut TypeParser<'_>, node: P<Node>) -> bool {
    if tp.is_node_direct_reference_to_effect_function_module_api(
        ast::skip_parentheses(node),
        "constUndefined",
    ) {
        return true;
    }
    let Some(lazy) = ets_typeparser::parse_lazy_expression(node, LazyExpressionFlags::Thunk) else {
        return false;
    };
    lazy.node().type_node().is_none() && crate::is_undefined_constant(tp, Some(lazy.expression()))
}

// go: internal/rules/option_match_to_combinator.go:227 singletonCallbackArrayLiteral ce6317c2e542dd32
pub(crate) fn singleton_callback_array_literal(
    tp: &mut TypeParser<'_>,
    callback: P<Node>,
) -> Option<P<Node>> {
    let lazy = ets_typeparser::parse_lazy_expression(
        callback,
        LazyExpressionFlags::AtMostOneParameter | LazyExpressionFlags::AtLeastOneParameter,
    )?;
    if lazy.node().type_node().is_some() {
        return None;
    }
    let parameter = *lazy.params().at(0);
    if !ets_typeparser::is_plain_identifier_parameter(parameter)
        || parameter.type_node().is_some()
        || parameter.as_parameter_declaration().question_token().is_some()
    {
        return None;
    }
    let returned = ast::skip_parentheses(lazy.expression());
    if returned.kind() != Kind::ArrayLiteralExpression {
        return None;
    }
    let elements = returned.as_array_literal_expression().elements.nodes();
    if elements.len() != 1 {
        return None;
    }
    let element = ast::skip_parentheses(elements[0]);
    if element.kind() != Kind::Identifier {
        return None;
    }
    let symbol = tp.get_symbol_at_location(parameter.name())?;
    if tp.get_symbol_at_location(element) != Some(symbol) {
        return None;
    }
    Some(returned)
}

// go: internal/rules/option_match_to_combinator.go:255 emptyArrayThunkLiteral 970ecb7326c171dd
pub(crate) fn empty_array_thunk_literal(node: P<Node>) -> Option<P<Node>> {
    let lazy = ets_typeparser::parse_lazy_expression(node, LazyExpressionFlags::Thunk)?;
    if lazy.node().type_node().is_some() {
        return None;
    }
    let returned = ast::skip_parentheses(lazy.expression());
    if returned.kind() != Kind::ArrayLiteralExpression {
        return None;
    }
    if !returned.as_array_literal_expression().elements.nodes().is_empty() {
        return None;
    }
    Some(returned)
}
