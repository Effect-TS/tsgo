package fixables

import (
	"github.com/effect-ts/tsgo/internal/fixable"
	"github.com/effect-ts/tsgo/internal/rewriter"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/ls"
)

var OptionMatchBooleanToPredicateFix = fixable.Fixable{
	Name:        "optionMatchBooleanToPredicate",
	Description: "Replace Option.match with Option.isSome, Option.isNone or Option.exists",
	ErrorCodes: []int32{
		tsdiag.X_0_expresses_this_check_more_directly_than_Option_match_folding_to_booleans_effect_optionMatchBooleanToPredicate.Code(),
	},
	FixIDs: []string{"optionMatchBooleanToPredicate_fix"},
	Run:    runOptionMatchBooleanToPredicateFix,
}

func runOptionMatchBooleanToPredicateFix(ctx *fixable.Context) []ls.CodeAction {
	for _, match := range rules.AnalyzeOptionMatchBooleanToPredicate(ctx.TypeParser, ctx.Checker, ctx.SourceFile) {
		if !match.Location.Intersects(ctx.Span) && !ctx.Span.ContainedBy(match.Location) {
			continue
		}
		transformation := match.Flow.Transformations().At(match.MatchStepIndex)
		qualifier := optionModuleQualifier(ctx, transformation.Callee())
		if qualifier == nil {
			continue
		}
		// The curried Option.exists(predicate)(self) does not type-check
		// (NoInfer on its element type), so a curried step becomes the
		// data-first Option.exists(self, predicate).
		curriedExists := match.Combinator == rules.OptionPredicateCombinatorExists &&
			transformation.Kind() == typeparser.TransformationKindCall
		if curriedExists && !isSideEffectFreePredicateExpression(match.OnSome) {
			continue
		}
		if action := ctx.NewFixAction(fixable.FixAction{
			Description: "Replace with Option." + string(match.Combinator),
			Run: func(tracker *rewriter.Tracker) {
				combinator := tracker.NewPropertyAccessExpression(tracker.DeepCloneNode(qualifier), nil, tracker.NewIdentifier(string(match.Combinator)), ast.NodeFlagsNone)
				ast.SetParentInChildren(combinator)
				if curriedExists {
					input := tracker.PipingFlowPrefixExpression(match.Flow, match.MatchStepIndex)
					if input == nil {
						return
					}
					call := tracker.NewCallExpression(
						combinator,
						nil,
						nil,
						tracker.NewNodeList([]*ast.Node{input, tracker.DeepCloneNode(match.OnSome)}),
						ast.NodeFlagsNone,
					)
					tracker.ReplacePipingFlowPrefix(match.SourceFile, match.Flow, match.MatchStepIndex+1, call)
					return
				}
				var arguments *ast.NodeList
				if match.Combinator == rules.OptionPredicateCombinatorExists {
					arguments = tracker.NewNodeList([]*ast.Node{tracker.DeepCloneNode(match.OnSome)})
				}
				tracker.ReplacePipingFlowTransformation(match.SourceFile, &transformation, rewriter.PipingFlowTransformationReplacement{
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

func isSideEffectFreePredicateExpression(node *ast.Node) bool {
	node = ast.SkipParentheses(node)
	return node.Kind == ast.KindArrowFunction || node.Kind == ast.KindFunctionExpression || identifierPath(node) != nil
}
