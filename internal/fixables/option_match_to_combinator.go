package fixables

import (
	"github.com/effect-ts/tsgo/internal/fixable"
	"github.com/effect-ts/tsgo/internal/rewriter"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/ls"
)

var OptionMatchToCombinatorFix = fixable.Fixable{
	Name:        "optionMatchToCombinator",
	Description: "Replace Option.match with an Option combinator",
	ErrorCodes: []int32{
		tsdiag.X_0_expresses_this_Option_match_more_directly_since_its_handlers_only_unwrap_the_Option_or_convert_it_to_an_array_effect_optionMatchToCombinator.Code(),
	},
	FixIDs: []string{"optionMatchToCombinator_fix"},
	Run:    runOptionMatchToCombinatorFix,
}

func runOptionMatchToCombinatorFix(ctx *fixable.Context) []ls.CodeAction {
	for _, match := range rules.AnalyzeOptionMatchToCombinator(ctx.TypeParser, ctx.Checker, ctx.SourceFile) {
		if !match.Location.Intersects(ctx.Span) && !ctx.Span.ContainedBy(match.Location) {
			continue
		}
		qualifier := optionModuleQualifier(ctx, match.Transformation.Callee())
		if qualifier == nil {
			continue
		}
		if action := ctx.NewFixAction(fixable.FixAction{
			Description: "Replace with Option." + string(match.Combinator),
			Run: func(tracker *rewriter.Tracker) {
				combinator := tracker.NewPropertyAccessExpression(tracker.DeepCloneNode(qualifier), nil, tracker.NewIdentifier(string(match.Combinator)), ast.NodeFlagsNone)
				ast.SetParentInChildren(combinator)
				var arguments *ast.NodeList
				if match.Combinator == rules.OptionCombinatorGetOrElse {
					arguments = tracker.NewNodeList([]*ast.Node{tracker.DeepCloneNode(match.OnNone)})
				}
				tracker.ReplacePipingFlowTransformation(match.SourceFile, match.Transformation, rewriter.PipingFlowTransformationReplacement{
					Callee:    combinator,
					Arguments: arguments,
				})
			},
		}); action != nil {
			return []ls.CodeAction{*action}
		}
	}
	return nil
}

func optionModuleQualifier(ctx *fixable.Context, callee *ast.Node) *ast.Node {
	callee = ast.SkipParentheses(callee)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return nil
	}
	qualifier := callee.AsPropertyAccessExpression().Expression
	if !ctx.TypeParser.IsExpressionEffectOptionModule(qualifier) {
		return nil
	}
	return qualifier
}
