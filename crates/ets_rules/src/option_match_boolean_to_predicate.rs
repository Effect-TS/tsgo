use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{self, Diagnostic, Kind, Node, OuterExpressionKinds, SourceFile};
use ets_shim::checker::{LiteralValue, SignatureKind, Type, TypeFlags};
use ets_shim::core::TextRange;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::{LazyExpressionFlags, PipingFlow, TransformationKind, TypeParser};

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::X_0_EXPRESSES_THIS_CHECK_MORE_DIRECTLY_THAN_OPTION_MATCH_FOLDING_TO_BOOLEANS_EFFECT_OPTION_MATCH_BOOLEAN_TO_PREDICATE;

// go: internal/rules/option_match_boolean_to_predicate.go:14 OptionMatchBooleanToPredicate da5c70b0f0aae37f
pub static OPTION_MATCH_BOOLEAN_TO_PREDICATE: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "optionMatchBooleanToPredicate",
    group: "style",
    description: "Suggests Option.isSome, Option.isNone or Option.exists when Option.match folds an Option to booleans",
    default_severity: Severity::Suggestion,
    supported_effect: vec!["v3", "v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let source_file = ctx.source_file;
        let matches = analyze_option_match_boolean_to_predicate(ctx.type_parser, Some(source_file));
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

// go: internal/rules/option_match_boolean_to_predicate.go:39 OptionPredicateCombinator 1ffd6f4371d9f958
// go: internal/rules/option_match_boolean_to_predicate.go:41 OptionPredicateCombinatorIsSome 030d1ceaae96b749
//
// Rust: Go's `string` type with its three constants, the only values it takes; `as_str` is Go's `string(c)`.
#[derive(Clone, Copy, PartialEq, Eq, Hash, Debug)]
pub enum OptionPredicateCombinator {
    IsSome,
    IsNone,
    Exists,
}

impl OptionPredicateCombinator {
    /// Rust-only: Go's `string(c)` of the constant.
    pub fn as_str(self) -> &'static str {
        match self {
            OptionPredicateCombinator::IsSome => "isSome",
            OptionPredicateCombinator::IsNone => "isNone",
            OptionPredicateCombinator::Exists => "exists",
        }
    }
}

// go: internal/rules/option_match_boolean_to_predicate.go:47 OptionMatchBooleanToPredicateMatch 835c2dc175d377d5
//
// Rust: Go's `*typeparser.PipingFlow` is never nil; the match owns a copy of the flow.
#[derive(Clone)]
pub struct OptionMatchBooleanToPredicateMatch {
    pub source_file: P<SourceFile>,
    pub location: TextRange,
    pub flow: PipingFlow,
    pub match_step_index: i64,
    pub combinator: OptionPredicateCombinator,
    pub on_some: P<Node>,
}

// go: internal/rules/option_match_boolean_to_predicate.go:56 AnalyzeOptionMatchBooleanToPredicate 4aa31e1e8d8c86e3
//
// Rust: Go's checker argument is reached through `tp.checker()`; the parser is never nil.
pub fn analyze_option_match_boolean_to_predicate(
    tp: &mut TypeParser<'_>,
    sf: Option<P<SourceFile>>,
) -> Vec<OptionMatchBooleanToPredicateMatch> {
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
            if !crate::has_only_two_property_assignments(handlers) {
                continue;
            }
            let on_none = ets_typeparser::object_literal_property_initializer(handlers, "onNone");
            let on_some = ets_typeparser::object_literal_property_initializer(handlers, "onSome");
            let (Some(on_none), Some(on_some)) = (on_none, on_some) else {
                continue;
            };

            let Some(none_value) = option_match_boolean_constant(tp, on_none) else {
                continue;
            };
            let some_constant = option_match_boolean_constant(tp, on_some);
            let some_is_constant = some_constant.is_some();
            let some_value = some_constant.unwrap_or(false);

            let combinator = if some_is_constant && !none_value && some_value {
                OptionPredicateCombinator::IsSome
            } else if some_is_constant && none_value && !some_value {
                OptionPredicateCombinator::IsNone
            } else if !some_is_constant
                && !none_value
                && !returns_wrapped_boolean_literal(on_some)
                && !is_left_to_option_match_to_combinator(tp, on_some)
                && is_option_exists_predicate(tp, flow, index, on_some)
            {
                OptionPredicateCombinator::Exists
            } else {
                continue;
            };

            matches.push(OptionMatchBooleanToPredicateMatch {
                source_file: sf,
                location: ets_shim::scanner::get_error_range_for_node(sf, transformation.callee()),
                flow: flow.clone(),
                match_step_index: index,
                combinator,
                on_some,
            });
        }
    }
    matches
}

// go: internal/rules/option_match_boolean_to_predicate.go:112 optionMatchBooleanConstant 6a2f35efb8ad2f0b
//
// Rust: Go's `(value, ok)` is `Option<value>`.
pub(crate) fn option_match_boolean_constant(
    tp: &mut TypeParser<'_>,
    handler: P<Node>,
) -> Option<bool> {
    let node = ast::skip_parentheses(handler);
    if tp.is_node_direct_reference_to_effect_function_module_api(node, "constTrue") {
        return Some(true);
    }
    if tp.is_node_direct_reference_to_effect_function_module_api(node, "constFalse") {
        return Some(false);
    }
    let value = crate::boolean_literal_handler(Some(handler));
    if value.is_none() || has_return_type_annotation(handler) {
        return None;
    }
    value
}

// go: internal/rules/option_match_boolean_to_predicate.go:126 hasReturnTypeAnnotation 20ca4cf8474d453c
pub(crate) fn has_return_type_annotation(function: P<Node>) -> bool {
    ast::skip_parentheses(function).type_node().is_some()
}

// go: internal/rules/option_match_boolean_to_predicate.go:130 returnsWrappedBooleanLiteral 4d26225b65a3d56a
pub(crate) fn returns_wrapped_boolean_literal(handler: P<Node>) -> bool {
    let lazy = ets_typeparser::parse_lazy_expression(
        handler,
        LazyExpressionFlags::AtMostOneParameter | LazyExpressionFlags::AllowMultiStatementBlock,
    );
    let Some(lazy) = lazy else {
        return false;
    };
    matches!(
        ast::skip_outer_expressions(lazy.expression(), OuterExpressionKinds::All).kind(),
        Kind::TrueKeyword | Kind::FalseKeyword
    )
}

// go: internal/rules/option_match_boolean_to_predicate.go:142 isLeftToOptionMatchToCombinator 2e8e2a147b72c71b
pub(crate) fn is_left_to_option_match_to_combinator(
    tp: &mut TypeParser<'_>,
    on_some: P<Node>,
) -> bool {
    crate::is_identity_callback(tp, on_some)
}

// go: internal/rules/option_match_boolean_to_predicate.go:146 isOptionExistsPredicate 4a7bf7b0bf53422b
//
// Rust: Go's checker argument is reached through `tp.checker()`; the members of a Rust type list are never nil.
pub(crate) fn is_option_exists_predicate(
    tp: &mut TypeParser<'_>,
    flow: &PipingFlow,
    index: i64,
    on_some: P<Node>,
) -> bool {
    let callback = ast::skip_parentheses(on_some);
    if callback.kind() == Kind::ArrowFunction || callback.kind() == Kind::FunctionExpression {
        let parameters = callback.parameters();
        if parameters.len() > 1 {
            return false;
        }
        if parameters.len() == 1 {
            let parameter = parameters[0];
            if !ets_typeparser::is_plain_identifier_parameter(parameter) {
                return false;
            }
            let parameter_type = tp.get_type_at_location(parameter.name());
            // A curried Option.match does not infer the element type for an
            // unannotated callback, so a parameter typed unknown or any is not
            // a predicate over the Option's elements and is not reported.
            if flow.transformations().at(index).kind() == TransformationKind::Call
                && parameter_type.is_none_or(|parameter_type| {
                    parameter_type.flags().intersects(TypeFlags::AnyOrUnknown)
                })
            {
                return false;
            }
            if parameter.type_node().is_some() {
                let input_type = PipingFlow::transformation_input_type(Some(flow), tp, index);
                let element_type = option_element_type(tp, input_type);
                let (Some(element_type), Some(parameter_type)) = (element_type, parameter_type)
                else {
                    return false;
                };
                if !tp.checker().is_type_identical_to(parameter_type, element_type) {
                    return false;
                }
            }
        }
    }

    let Some(predicate_type) = tp.get_type_at_location(on_some) else {
        return false;
    };
    let signatures = tp.checker().get_signatures_of_type(predicate_type, SignatureKind::Call);
    if signatures.len() != 1 {
        return false;
    }
    let return_type = tp.checker().get_return_type_of_signature(signatures[0]);
    for member in tp.unroll_union_members(return_type).unwrap_or_default() {
        if !member.flags().intersects(TypeFlags::BooleanLike) {
            return false;
        }
    }
    true
}

// go: internal/rules/option_match_boolean_to_predicate.go:194 optionElementType c5c5a5dfcde1fd01
//
// Rust: the members of a Rust type list are never nil.
pub(crate) fn option_element_type(
    tp: &mut TypeParser<'_>,
    option_type: Option<P<Type>>,
) -> Option<P<Type>> {
    let option_type = option_type?;
    let mut some: Option<P<Type>> = None;
    for member in tp.unroll_union_members(option_type).unwrap_or_default() {
        let Some(tag) = tp.get_type_of_property_by_name(member, "_tag") else {
            continue;
        };
        if !tag.flags().intersects(TypeFlags::StringLiteral) {
            continue;
        }
        let Some(LiteralValue::String("Some")) = tag.as_literal_type().value() else {
            continue;
        };
        if some.is_some() {
            return None;
        }
        some = Some(member);
    }
    let some = some?;
    tp.get_type_of_property_by_name(some, "value")
}
