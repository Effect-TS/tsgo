use std::sync::LazyLock;

use ets_fixable::{Context, FixAction, Fixable};
use ets_rewriter::PipingFlowTransformationReplacement;
use ets_rules::OptionCombinator;
use ets_shim::ast::{self, Kind, Node, NodeFlags};
use ets_shim::core::P;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::ls::CodeAction;

/// Rust-only: the fixable's diagnostic message (Go spells it out in `ErrorCodes`).
static MESSAGE: &Message = &tsdiag::X_0_EXPRESSES_THIS_OPTION_MATCH_MORE_DIRECTLY_SINCE_ITS_HANDLERS_ONLY_UNWRAP_THE_OPTION_OR_CONVERT_IT_TO_AN_ARRAY_EFFECT_OPTION_MATCH_TO_COMBINATOR;

// go: internal/fixables/option_match_to_combinator.go:12 OptionMatchToCombinatorFix 9f393907e508377e
pub static OPTION_MATCH_TO_COMBINATOR_FIX: LazyLock<Fixable> = LazyLock::new(|| Fixable {
    name: "optionMatchToCombinator",
    description: "Replace Option.match with an Option combinator",
    error_codes: vec![MESSAGE.code()],
    fix_ids: vec!["optionMatchToCombinator_fix"],
    run: run_option_match_to_combinator_fix,
});

// go: internal/fixables/option_match_to_combinator.go:22 runOptionMatchToCombinatorFix 1b9385c4c29dabee
fn run_option_match_to_combinator_fix(ctx: &mut Context<'_, '_>) -> Vec<CodeAction> {
    let sf = ctx.source_file;
    for m in ets_rules::analyze_option_match_to_combinator(&mut ctx.type_parser, Some(sf)) {
        if !m.location.intersects(ctx.span) && !ctx.span.contained_by(m.location) {
            continue;
        }
        let Some(qualifier) = option_module_qualifier(ctx, m.transformation.callee()) else {
            continue;
        };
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
                let mut arguments = None;
                if m.combinator == OptionCombinator::GetOrElse {
                    arguments =
                        Some(tracker.new_node_list(vec![
                            tracker.deep_clone_node(Some(m.on_none)).unwrap(),
                        ]));
                }
                tracker.replace_piping_flow_transformation(
                    Some(m.source_file),
                    Some(&m.transformation),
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

// go: internal/fixables/option_match_to_combinator.go:52 optionModuleQualifier 8485e9634dda614d
pub(crate) fn option_module_qualifier(
    ctx: &mut Context<'_, '_>,
    callee: P<Node>,
) -> Option<P<Node>> {
    let callee = ast::skip_parentheses(callee);
    if callee.kind() != Kind::PropertyAccessExpression {
        return None;
    }
    let qualifier = callee.as_property_access_expression().expression;
    if !ctx.type_parser.is_expression_effect_option_module(qualifier) {
        return None;
    }
    Some(qualifier)
}
