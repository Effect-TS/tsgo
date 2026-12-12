package fixables

import (
	"github.com/effect-ts/tsgo/internal/fixable"
	"github.com/effect-ts/tsgo/internal/rewriter"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/ls"
)

var EmptySchemaStructInToolFix = fixable.Fixable{
	Name:        "emptySchemaStructInTool",
	Description: "Replace with Tool.EmptyParams",
	ErrorCodes: []int32{
		tsdiag.Schema_Struct_as_tool_parameters_breaks_structured_output_schema_generation_for_some_providers_Use_Tool_EmptyParams_instead_effect_emptySchemaStructInTool.Code(),
	},
	FixIDs: []string{"emptySchemaStructInTool_fix"},
	Run:    runEmptySchemaStructInToolFix,
}

// runEmptySchemaStructInToolFix replaces Schema.Struct({}) with EmptyParams on
// the qualifier of the Tool.make or Tool.dynamic call, such as Tool or AiTool.
// A callee without a Tool module qualifier gets no fix.
func runEmptySchemaStructInToolFix(ctx *fixable.Context) []ls.CodeAction {
	sf := ctx.SourceFile
	for _, match := range rules.AnalyzeEmptySchemaStructInTool(ctx.TypeParser, sf) {
		if !match.Location.Intersects(ctx.Span) && !ctx.Span.ContainedBy(match.Location) {
			continue
		}
		if !ast.IsPropertyAccessExpression(match.ToolCallee) {
			continue
		}
		qualifier := match.ToolCallee.AsPropertyAccessExpression().Expression
		if !ctx.TypeParser.IsExpressionEffectAiToolModule(qualifier) ||
			!typeHasMember(ctx, ctx.TypeParser.GetTypeAtLocation(qualifier), aiToolModuleMember(ctx, "EmptyParams")) {
			continue
		}
		if action := ctx.NewFixAction(fixable.FixAction{
			Description: "Replace with Tool.EmptyParams",
			Run: func(tracker *rewriter.Tracker) {
				replacement := tracker.NewPropertyAccessExpression(tracker.DeepCloneNode(qualifier), nil, tracker.NewIdentifier("EmptyParams"), ast.NodeFlagsNone)
				ast.SetParentInChildren(replacement)
				tracker.ReplacePipingFlowPrefix(sf, match.Flow, 1, replacement)
			},
		}); action != nil {
			return []ls.CodeAction{*action}
		}
	}
	return nil
}

func aiToolModuleMember(ctx *fixable.Context, name string) moduleMember {
	return moduleMember{
		name:     name,
		isModule: ctx.TypeParser.IsExpressionEffectAiToolModule,
		isMember: func(node *ast.Node) bool { return ctx.TypeParser.IsNodeReferenceToEffectAiToolModuleApi(node, name) },
	}
}
