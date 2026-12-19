package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

var OptionMatchBooleanToPredicate = rule.Rule{
	Name:            "optionMatchBooleanToPredicate",
	Group:           "style",
	Description:     "Suggests Option.isSome, Option.isNone or Option.exists when Option.match folds an Option to booleans",
	DefaultSeverity: etscore.SeveritySuggestion,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.X_0_expresses_this_check_more_directly_than_Option_match_folding_to_booleans_effect_optionMatchBooleanToPredicate.Code(),
	},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		matches := AnalyzeOptionMatchBooleanToPredicate(ctx.TypeParser, ctx.Checker, ctx.SourceFile)
		diagnostics := make([]*ast.Diagnostic, len(matches))
		for i, match := range matches {
			diagnostics[i] = ctx.NewDiagnostic(
				match.SourceFile,
				match.Location,
				tsdiag.X_0_expresses_this_check_more_directly_than_Option_match_folding_to_booleans_effect_optionMatchBooleanToPredicate,
				nil,
				"Option."+string(match.Combinator),
			)
		}
		return diagnostics
	},
}

type OptionPredicateCombinator string

const (
	OptionPredicateCombinatorIsSome OptionPredicateCombinator = "isSome"
	OptionPredicateCombinatorIsNone OptionPredicateCombinator = "isNone"
	OptionPredicateCombinatorExists OptionPredicateCombinator = "exists"
)

type OptionMatchBooleanToPredicateMatch struct {
	SourceFile     *ast.SourceFile
	Location       core.TextRange
	Flow           *typeparser.PipingFlow
	MatchStepIndex int
	Combinator     OptionPredicateCombinator
	OnSome         *ast.Node
}

func AnalyzeOptionMatchBooleanToPredicate(tp *typeparser.TypeParser, c *checker.Checker, sf *ast.SourceFile) []OptionMatchBooleanToPredicateMatch {
	if tp == nil || c == nil || sf == nil {
		return nil
	}

	var matches []OptionMatchBooleanToPredicateMatch
	for _, flow := range tp.PipingFlows(sf, true).All() {
		for index := range flow.Transformations().All() {
			transformation := flow.Transformations().At(index)
			if transformation.Args().Len() != 1 || HasExplicitTypeArguments(&transformation) ||
				!tp.IsNodeReferenceToEffectOptionModuleApi(transformation.Callee(), "match") {
				continue
			}

			handlers := transformation.Args().At(0)
			if !hasOnlyTwoPropertyAssignments(handlers) {
				continue
			}
			onNone := typeparser.ObjectLiteralPropertyInitializer(handlers, "onNone")
			onSome := typeparser.ObjectLiteralPropertyInitializer(handlers, "onSome")
			if onNone == nil || onSome == nil {
				continue
			}

			noneValue, ok := optionMatchBooleanConstant(tp, onNone)
			if !ok {
				continue
			}
			someValue, someIsConstant := optionMatchBooleanConstant(tp, onSome)

			var combinator OptionPredicateCombinator
			switch {
			case someIsConstant && !noneValue && someValue:
				combinator = OptionPredicateCombinatorIsSome
			case someIsConstant && noneValue && !someValue:
				combinator = OptionPredicateCombinatorIsNone
			case !someIsConstant && !noneValue && !returnsWrappedBooleanLiteral(onSome) &&
				!isLeftToOptionMatchToCombinator(tp, onSome) && isOptionExistsPredicate(tp, c, flow, index, onSome):
				combinator = OptionPredicateCombinatorExists
			default:
				continue
			}

			matches = append(matches, OptionMatchBooleanToPredicateMatch{
				SourceFile:     sf,
				Location:       scanner.GetErrorRangeForNode(sf, transformation.Callee()),
				Flow:           flow,
				MatchStepIndex: index,
				Combinator:     combinator,
				OnSome:         onSome,
			})
		}
	}
	return matches
}

func optionMatchBooleanConstant(tp *typeparser.TypeParser, handler *ast.Node) (value bool, ok bool) {
	switch node := ast.SkipParentheses(handler); {
	case tp.IsNodeDirectReferenceToEffectFunctionModuleApi(node, "constTrue"):
		return true, true
	case tp.IsNodeDirectReferenceToEffectFunctionModuleApi(node, "constFalse"):
		return false, true
	}
	value, ok = booleanLiteralHandler(handler)
	if !ok || hasReturnTypeAnnotation(handler) {
		return false, false
	}
	return value, true
}

func hasReturnTypeAnnotation(function *ast.Node) bool {
	return ast.SkipParentheses(function).Type() != nil
}

func returnsWrappedBooleanLiteral(handler *ast.Node) bool {
	lazy := typeparser.ParseLazyExpression(handler, typeparser.LazyExpressionAtMostOneParameter|typeparser.LazyExpressionAllowMultiStatementBlock)
	if lazy == nil {
		return false
	}
	switch ast.SkipOuterExpressions(lazy.Expression(), ast.OEKAll).Kind {
	case ast.KindTrueKeyword, ast.KindFalseKeyword:
		return true
	}
	return false
}

func isLeftToOptionMatchToCombinator(tp *typeparser.TypeParser, onSome *ast.Node) bool {
	return isIdentityCallback(tp, onSome)
}

func isOptionExistsPredicate(tp *typeparser.TypeParser, c *checker.Checker, flow *typeparser.PipingFlow, index int, onSome *ast.Node) bool {
	if callback := ast.SkipParentheses(onSome); callback.Kind == ast.KindArrowFunction || callback.Kind == ast.KindFunctionExpression {
		parameters := callback.Parameters()
		if len(parameters) > 1 {
			return false
		}
		if len(parameters) == 1 {
			parameter := parameters[0]
			if !typeparser.IsPlainIdentifierParameter(parameter) {
				return false
			}
			parameterType := tp.GetTypeAtLocation(parameter.Name())
			// A curried Option.match does not infer the element type for an
			// unannotated callback, so a parameter typed unknown or any is not
			// a predicate over the Option's elements and is not reported.
			if flow.Transformations().At(index).Kind() == typeparser.TransformationKindCall &&
				(parameterType == nil || parameterType.Flags()&checker.TypeFlagsAnyOrUnknown != 0) {
				return false
			}
			if parameter.Type() != nil {
				elementType := optionElementType(tp, flow.TransformationInputType(index))
				if elementType == nil || parameterType == nil || !checker.Checker_isTypeIdenticalTo(c, parameterType, elementType) {
					return false
				}
			}
		}
	}

	predicateType := tp.GetTypeAtLocation(onSome)
	if predicateType == nil {
		return false
	}
	signatures := c.GetSignaturesOfType(predicateType, checker.SignatureKindCall)
	if len(signatures) != 1 {
		return false
	}
	returnType := c.GetReturnTypeOfSignature(signatures[0])
	if returnType == nil {
		return false
	}
	for _, member := range tp.UnrollUnionMembers(returnType) {
		if member == nil || member.Flags()&checker.TypeFlagsBooleanLike == 0 {
			return false
		}
	}
	return true
}

func optionElementType(tp *typeparser.TypeParser, optionType *checker.Type) *checker.Type {
	if optionType == nil {
		return nil
	}
	var some *checker.Type
	for _, member := range tp.UnrollUnionMembers(optionType) {
		if member == nil {
			continue
		}
		tag := tp.GetTypeOfPropertyByName(member, "_tag")
		if tag == nil || tag.Flags()&checker.TypeFlagsStringLiteral == 0 {
			continue
		}
		if value, ok := tag.AsLiteralType().Value().(string); !ok || value != "Some" {
			continue
		}
		if some != nil {
			return nil
		}
		some = member
	}
	if some == nil {
		return nil
	}
	return tp.GetTypeOfPropertyByName(some, "value")
}
