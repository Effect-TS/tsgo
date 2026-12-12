package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// EmptySchemaStructInTool reports Schema.Struct({}) passed as the parameters
// of an Effect AI tool, where Tool.EmptyParams is the supported empty schema.
var EmptySchemaStructInTool = rule.Rule{
	Name:            "emptySchemaStructInTool",
	Group:           "correctness",
	Description:     "Reports Schema.Struct({}) used as AI tool parameters, which breaks structured-output schema generation for some providers",
	DefaultSeverity: etscore.SeveritySuggestion,
	SupportedEffect: []string{"v4"},
	Codes: []int32{
		tsdiag.Schema_Struct_as_tool_parameters_breaks_structured_output_schema_generation_for_some_providers_Use_Tool_EmptyParams_instead_effect_emptySchemaStructInTool.Code(),
	},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		matches := AnalyzeEmptySchemaStructInTool(ctx.TypeParser, ctx.SourceFile)
		diags := make([]*ast.Diagnostic, len(matches))
		for i, m := range matches {
			diags[i] = ctx.NewDiagnostic(m.SourceFile, m.Location, tsdiag.Schema_Struct_as_tool_parameters_breaks_structured_output_schema_generation_for_some_providers_Use_Tool_EmptyParams_instead_effect_emptySchemaStructInTool, nil)
		}
		return diags
	},
}

// EmptySchemaStructInToolMatch holds what the diagnostic and its quick fix need.
type EmptySchemaStructInToolMatch struct {
	SourceFile *ast.SourceFile
	Location   core.TextRange
	Flow       *typeparser.PipingFlow // The Schema.Struct({}) flow, the whole parameters value
	ToolCallee *ast.Node              // The Tool.make or Tool.dynamic callee receiving the parameters
}

// AnalyzeEmptySchemaStructInTool finds flows that are exactly Schema.Struct({})
// and are the parameters value of a Tool.make or Tool.dynamic options object.
func AnalyzeEmptySchemaStructInTool(tp *typeparser.TypeParser, sf *ast.SourceFile) []EmptySchemaStructInToolMatch {
	if tp == nil || sf == nil {
		return nil
	}

	var matches []EmptySchemaStructInToolMatch
	for _, flow := range tp.PipingFlows(sf, false).All() {
		if !flow.MatchesExactly(
			func(subject typeparser.PipingFlowSubject) bool { return isEmptyObjectLiteral(subject.Node()) },
			func(step typeparser.PipingFlowTransformation) bool {
				return step.Args().Len() == 0 && tp.IsNodeReferenceToEffectSchemaModuleApi(step.Callee(), "Struct")
			},
		) {
			continue
		}
		toolCallee := toolParametersCallee(tp, flow.Node())
		if toolCallee == nil {
			continue
		}
		matches = append(matches, EmptySchemaStructInToolMatch{
			SourceFile: sf,
			Location:   scanner.GetErrorRangeForNode(sf, flow.Node()),
			Flow:       flow,
			ToolCallee: toolCallee,
		})
	}
	return matches
}

func isEmptyObjectLiteral(node *ast.Node) bool {
	if node == nil || node.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	properties := node.AsObjectLiteralExpression().Properties
	return properties == nil || len(properties.Nodes) == 0
}

// toolParametersCallee returns the callee of Tool.make(name, options) or
// Tool.dynamic(name, options) when value is the `parameters` property of
// options, or nil otherwise. This is a context check on the enclosing call,
// which is never a flow step: both constructors are overloaded.
func toolParametersCallee(tp *typeparser.TypeParser, value *ast.Node) *ast.Node {
	property := value.Parent
	if property == nil || property.Kind != ast.KindPropertyAssignment || property.Initializer() != value {
		return nil
	}
	name := property.Name()
	if name == nil || (name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral) || name.Text() != "parameters" {
		return nil
	}
	options := property.Parent
	if options == nil || options.Kind != ast.KindObjectLiteralExpression {
		return nil
	}
	call := options.Parent
	if call == nil || call.Kind != ast.KindCallExpression {
		return nil
	}
	arguments := call.AsCallExpression().Arguments
	if arguments == nil || len(arguments.Nodes) != 2 || arguments.Nodes[1] != options {
		return nil
	}
	callee := call.AsCallExpression().Expression
	if !tp.IsNodeReferenceToEffectAiToolModuleApi(callee, "make") && !tp.IsNodeReferenceToEffectAiToolModuleApi(callee, "dynamic") {
		return nil
	}
	return callee
}
