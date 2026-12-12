use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind, Node, SourceFile};
use ets_shim::core::TextRange;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::{PipingFlow, PipingFlowSubject, PipingFlowTransformation, TypeParser};

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::SCHEMA_STRUCT_AS_TOOL_PARAMETERS_BREAKS_STRUCTURED_OUTPUT_SCHEMA_GENERATION_FOR_SOME_PROVIDERS_USE_TOOL_EMPTY_PARAMS_INSTEAD_EFFECT_EMPTY_SCHEMA_STRUCT_IN_TOOL;

// go: internal/rules/empty_schema_struct_in_tool.go:15 EmptySchemaStructInTool acdc535218ebe929
// EmptySchemaStructInTool reports Schema.Struct({}) passed as the parameters
// of an Effect AI tool, where Tool.EmptyParams is the supported empty schema.
pub static EMPTY_SCHEMA_STRUCT_IN_TOOL: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "emptySchemaStructInTool",
    group: "correctness",
    description: "Reports Schema.Struct({}) used as AI tool parameters, which breaks structured-output schema generation for some providers",
    default_severity: Severity::Suggestion,
    supported_effect: vec!["v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let source_file = ctx.source_file;
        let matches = analyze_empty_schema_struct_in_tool(ctx.type_parser, source_file);
        let mut diags = Vec::with_capacity(matches.len());
        for m in &matches {
            diags.push(ctx.new_diagnostic(m.source_file, m.location, MESSAGE, &[], &[]));
        }
        diags
    },
});

// go: internal/rules/empty_schema_struct_in_tool.go:35 EmptySchemaStructInToolMatch 440575c2711a9637
// EmptySchemaStructInToolMatch holds what the diagnostic and its quick fix need.
//
// Rust: Go's `*typeparser.PipingFlow` (into the parser's cached flows) is a clone of the flow.
#[derive(Clone)]
pub struct EmptySchemaStructInToolMatch {
    pub source_file: P<SourceFile>,
    pub location: TextRange,
    pub flow: PipingFlow, // The Schema.Struct({}) flow, the whole parameters value
    pub tool_callee: P<Node>, // The Tool.make or Tool.dynamic callee receiving the parameters
}

// go: internal/rules/empty_schema_struct_in_tool.go:44 AnalyzeEmptySchemaStructInTool 29c302ddca075d1d
// AnalyzeEmptySchemaStructInTool finds flows that are exactly Schema.Struct({})
// and are the parameters value of a Tool.make or Tool.dynamic options object.
//
// Rust: Go's nil parser and source file checks have no counterpart (both are references).
pub fn analyze_empty_schema_struct_in_tool(
    tp: &mut TypeParser<'_>,
    sf: P<SourceFile>,
) -> Vec<EmptySchemaStructInToolMatch> {
    let mut matches = Vec::new();
    let flows = tp.piping_flows(sf, false);
    for flow in flows.iter().flat_map(|flows| flows.iter()) {
        if !PipingFlow::matches_exactly(
            Some(flow),
            tp,
            &|_: &mut TypeParser<'_>, subject: &PipingFlowSubject| {
                is_empty_object_literal(subject.node())
            },
            &[&|tp: &mut TypeParser<'_>, step: &PipingFlowTransformation| {
                step.args().len() == 0
                    && tp.is_node_reference_to_effect_schema_module_api(step.callee(), "Struct")
            }],
        ) {
            continue;
        }
        let Some(tool_callee) = tool_parameters_callee(tp, flow.node()) else {
            continue;
        };
        matches.push(EmptySchemaStructInToolMatch {
            source_file: sf,
            location: ets_shim::scanner::get_error_range_for_node(sf, flow.node()),
            flow: flow.clone(),
            tool_callee,
        });
    }
    matches
}

// go: internal/rules/empty_schema_struct_in_tool.go:73 isEmptyObjectLiteral 043fb168bcdde8ca
pub(crate) fn is_empty_object_literal(node: Option<P<Node>>) -> bool {
    let Some(node) = node else {
        return false;
    };
    if node.kind() != Kind::ObjectLiteralExpression {
        return false;
    }
    node.as_object_literal_expression().properties().nodes().is_empty()
}

// go: internal/rules/empty_schema_struct_in_tool.go:85 toolParametersCallee cb8c05244f5a3be5
// toolParametersCallee returns the callee of Tool.make(name, options) or
// Tool.dynamic(name, options) when value is the `parameters` property of
// options, or nil otherwise. This is a context check on the enclosing call,
// which is never a flow step: both constructors are overloaded.
pub(crate) fn tool_parameters_callee(tp: &mut TypeParser<'_>, value: P<Node>) -> Option<P<Node>> {
    let property = value.parent()?;
    if property.kind() != Kind::PropertyAssignment || property.initializer() != Some(value) {
        return None;
    }
    let name = property.name()?;
    if (name.kind() != Kind::Identifier && name.kind() != Kind::StringLiteral)
        || name.text() != "parameters"
    {
        return None;
    }
    let options = property.parent()?;
    if options.kind() != Kind::ObjectLiteralExpression {
        return None;
    }
    let call = options.parent()?;
    if call.kind() != Kind::CallExpression {
        return None;
    }
    let arguments = call.as_call_expression().arguments().nodes();
    if arguments.len() != 2 || arguments[1] != options {
        return None;
    }
    let callee = call.as_call_expression().expression();
    if !tp.is_node_reference_to_effect_ai_tool_module_api(callee, "make")
        && !tp.is_node_reference_to_effect_ai_tool_module_api(callee, "dynamic")
    {
        return None;
    }
    Some(callee)
}
