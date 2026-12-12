use std::sync::LazyLock;

use ets_fixable::{Context, FixAction, Fixable};
use ets_shim::ast::{self, NodeFlags};
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::ls::CodeAction;

/// Rust-only: the fixable's message (Go spells it out in `ErrorCodes`).
static MESSAGE: &Message = &tsdiag::SCHEMA_STRUCT_AS_TOOL_PARAMETERS_BREAKS_STRUCTURED_OUTPUT_SCHEMA_GENERATION_FOR_SOME_PROVIDERS_USE_TOOL_EMPTY_PARAMS_INSTEAD_EFFECT_EMPTY_SCHEMA_STRUCT_IN_TOOL;

// go: internal/fixables/empty_schema_struct_in_tool.go:13 EmptySchemaStructInToolFix bcfd6f6ab3853a25
pub static EMPTY_SCHEMA_STRUCT_IN_TOOL_FIX: LazyLock<Fixable> = LazyLock::new(|| Fixable {
    name: "emptySchemaStructInTool",
    description: "Replace with Tool.EmptyParams",
    error_codes: vec![MESSAGE.code()],
    fix_ids: vec!["emptySchemaStructInTool_fix"],
    run: run_empty_schema_struct_in_tool_fix,
});

// go: internal/fixables/empty_schema_struct_in_tool.go:27 runEmptySchemaStructInToolFix 0fb67f9f2fd68121
// runEmptySchemaStructInToolFix replaces Schema.Struct({}) with EmptyParams on
// the qualifier of the Tool.make or Tool.dynamic call, such as Tool or AiTool.
// A callee without a Tool module qualifier gets no fix. The module check
// already requires an EmptyParams export, so the member is not checked again.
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
        if let Some(action) = ctx.new_fix_action(FixAction {
            description: "Replace with ".to_string()
                + &ets_shim::scanner::get_text_of_node(qualifier)
                + ".EmptyParams",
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
