use std::sync::LazyLock;

use ets_fixable::{Context, FixAction, Fixable};
use ets_shim::ast::{self, NodeFlags};
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::ls::CodeAction;

use crate::*;

/// Rust-only: the fixable's message (Go spells it out in `ErrorCodes`).
static MESSAGE: &Message = &tsdiag::SCHEMA_STRUCT_AS_TOOL_PARAMETERS_BREAKS_STRUCTURED_OUTPUT_SCHEMA_GENERATION_FOR_SOME_PROVIDERS_USE_TOOL_EMPTY_PARAMS_INSTEAD_EFFECT_EMPTY_SCHEMA_STRUCT_IN_TOOL;

// go: internal/fixables/empty_schema_struct_in_tool.go:12 EmptySchemaStructInToolFix bcfd6f6ab3853a25
pub static EMPTY_SCHEMA_STRUCT_IN_TOOL_FIX: LazyLock<Fixable> = LazyLock::new(|| Fixable {
    name: "emptySchemaStructInTool",
    description: "Replace with Tool.EmptyParams",
    error_codes: vec![MESSAGE.code()],
    fix_ids: vec!["emptySchemaStructInTool_fix"],
    run: run_empty_schema_struct_in_tool_fix,
});

// go: internal/fixables/empty_schema_struct_in_tool.go:25 runEmptySchemaStructInToolFix cf07656484574d30
// runEmptySchemaStructInToolFix replaces Schema.Struct({}) with EmptyParams on
// the qualifier of the Tool.make or Tool.dynamic call, such as Tool or AiTool.
// A callee without a Tool module qualifier gets no fix.
fn run_empty_schema_struct_in_tool_fix(ctx: &mut Context<'_, '_>) -> Vec<CodeAction> {
    let sf = ctx.source_file;
    for m in ets_rules::analyze_empty_schema_struct_in_tool(&mut ctx.type_parser, sf) {
        if !m.location.intersects(ctx.span) && !ctx.span.contained_by(m.location) {
            continue;
        }
        if !ast::is_property_access_expression(m.tool_callee) {
            continue;
        }
        let qualifier = m.tool_callee.as_property_access_expression().expression();
        if !ctx.type_parser.is_expression_effect_ai_tool_module(qualifier) {
            continue;
        }
        let qualifier_type = ctx.type_parser.get_type_at_location(qualifier);
        if !type_has_member(ctx, qualifier_type, &ai_tool_module_member("EmptyParams")) {
            continue;
        }
        if let Some(action) = ctx.new_fix_action(FixAction {
            description: "Replace with Tool.EmptyParams".to_string(),
            run: Box::new(move |tracker| {
                let replacement = tracker.new_property_access_expression(
                    tracker.deep_clone_node(Some(qualifier)).unwrap(),
                    None,
                    tracker.new_identifier("EmptyParams"),
                    NodeFlags::None,
                );
                ast::set_parent_in_children(replacement);
                tracker.replace_piping_flow_prefix(Some(sf), Some(&m.flow), 1, Some(replacement));
            }),
        }) {
            return vec![action];
        }
    }
    Vec::new()
}

// go: internal/fixables/empty_schema_struct_in_tool.go:53 aiToolModuleMember e43e04b49165f882
//
// Rust: the predicates get the type parser as an argument, so Go's `ctx` parameter drops.
#[expect(
    clippy::redundant_closure_for_method_calls,
    reason = "the method path is not general over the parser's lifetime"
)]
fn ai_tool_module_member(name: &'static str) -> ModuleMember {
    ModuleMember {
        name,
        is_module: Box::new(|tp, node| tp.is_expression_effect_ai_tool_module(node)),
        is_member: Box::new(move |tp, node| {
            tp.is_node_reference_to_effect_ai_tool_module_api(node, name)
        }),
    }
}
