use std::sync::LazyLock;

use ets_fixable::{Context, FixAction, Fixable};
use ets_rewriter::PipingFlowTransformationReplacement;
use ets_rules::OptionPredicateCombinator;
use ets_shim::ast::{self, Kind, Node, NodeFlags};
use ets_shim::core::P;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::ls::CodeAction;
use ets_typeparser::TransformationKind;

use crate::*;

/// Rust-only: the fixable's diagnostic message (Go spells it out in `ErrorCodes`).
static MESSAGE: &Message = &tsdiag::X_0_EXPRESSES_THIS_CHECK_MORE_DIRECTLY_THAN_OPTION_MATCH_FOLDING_TO_BOOLEANS_EFFECT_OPTION_MATCH_BOOLEAN_TO_PREDICATE;

// go: internal/fixables/option_match_boolean_to_predicate.go:13 OptionMatchBooleanToPredicateFix ca0e6cf2ed78e8b6
pub static OPTION_MATCH_BOOLEAN_TO_PREDICATE_FIX: LazyLock<Fixable> = LazyLock::new(|| Fixable {
    name: "optionMatchBooleanToPredicate",
    description: "Replace Option.match with Option.isSome, Option.isNone or Option.exists",
    error_codes: vec![MESSAGE.code()],
    fix_ids: vec!["optionMatchBooleanToPredicate_fix"],
    run: run_option_match_boolean_to_predicate_fix,
});

// go: internal/fixables/option_match_boolean_to_predicate.go:23 runOptionMatchBooleanToPredicateFix cd97fd27f0ec58c0
//
// Rust: Go's `transformation` is a copy of the flow's step; the fix action's closure moves that copy with the
// match.
fn run_option_match_boolean_to_predicate_fix(ctx: &mut Context<'_, '_>) -> Vec<CodeAction> {
    let sf = ctx.source_file;
    for m in ets_rules::analyze_option_match_boolean_to_predicate(&mut ctx.type_parser, Some(sf)) {
        if !m.location.intersects(ctx.span) && !ctx.span.contained_by(m.location) {
            continue;
        }
        let transformation = m.flow.transformations().at(m.match_step_index).clone();
        let Some(qualifier) = option_module_qualifier(ctx, transformation.callee()) else {
            continue;
        };
        // The curried Option.exists(predicate)(self) does not type-check
        // (NoInfer on its element type), so a curried step becomes the
        // data-first Option.exists(self, predicate).
        let curried_exists = m.combinator == OptionPredicateCombinator::Exists
            && transformation.kind() == TransformationKind::Call;
        if curried_exists && !is_side_effect_free_predicate_expression(m.on_some) {
            continue;
        }
        if let Some(action) = ctx.new_fix_action(FixAction {
            description: format!("Replace with Option.{}", m.combinator.as_str()),
            run: Box::new(move |tracker| {
                let combinator = tracker.new_property_access_expression(
                    tracker.deep_clone_node(Some(qualifier)).unwrap(),
                    None,
                    tracker.new_identifier(m.combinator.as_str()),
                    NodeFlags::None,
                );
                ast::set_parent_in_children(combinator);
                if curried_exists {
                    let Some(input) =
                        tracker.piping_flow_prefix_expression(Some(&m.flow), m.match_step_index)
                    else {
                        return;
                    };
                    let call = tracker.new_call_expression(
                        combinator,
                        None,
                        None,
                        tracker.new_node_list(vec![
                            input,
                            tracker.deep_clone_node(Some(m.on_some)).unwrap(),
                        ]),
                        NodeFlags::None,
                    );
                    tracker.replace_piping_flow_prefix(
                        Some(m.source_file),
                        Some(&m.flow),
                        m.match_step_index + 1,
                        Some(call),
                    );
                    return;
                }
                let mut arguments = None;
                if m.combinator == OptionPredicateCombinator::Exists {
                    arguments =
                        Some(tracker.new_node_list(vec![
                            tracker.deep_clone_node(Some(m.on_some)).unwrap(),
                        ]));
                }
                tracker.replace_piping_flow_transformation(
                    Some(m.source_file),
                    Some(&transformation),
                    PipingFlowTransformationReplacement {
                        callee: Some(combinator),
                        arguments,
                        ..Default::default()
                    },
                );
            }),
        }) {
            return vec![action];
        }
    }
    Vec::new()
}

// go: internal/fixables/option_match_boolean_to_predicate.go:77 isSideEffectFreePredicateExpression 7bb65c7c8ea21306
pub(crate) fn is_side_effect_free_predicate_expression(node: P<Node>) -> bool {
    let node = ast::skip_parentheses(node);
    node.kind() == Kind::ArrowFunction
        || node.kind() == Kind::FunctionExpression
        || identifier_path(node).is_some()
}
