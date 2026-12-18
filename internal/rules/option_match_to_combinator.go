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

var OptionMatchToCombinator = rule.Rule{
	Name:            "optionMatchToCombinator",
	Group:           "style",
	Description:     "Suggests Option.getOrNull, Option.getOrUndefined, Option.getOrElse or Option.toArray when Option.match only unwraps the Option or converts it to an array",
	DefaultSeverity: etscore.SeveritySuggestion,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.X_0_expresses_this_Option_match_more_directly_since_its_handlers_only_unwrap_the_Option_or_convert_it_to_an_array_effect_optionMatchToCombinator.Code(),
	},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		matches := AnalyzeOptionMatchToCombinator(ctx.TypeParser, ctx.Checker, ctx.SourceFile)
		diagnostics := make([]*ast.Diagnostic, len(matches))
		for i, match := range matches {
			diagnostics[i] = ctx.NewDiagnostic(
				match.SourceFile,
				match.Location,
				tsdiag.X_0_expresses_this_Option_match_more_directly_since_its_handlers_only_unwrap_the_Option_or_convert_it_to_an_array_effect_optionMatchToCombinator,
				nil,
				"Option."+string(match.Combinator),
			)
		}
		return diagnostics
	},
}

type OptionCombinator string

const (
	OptionCombinatorGetOrNull      OptionCombinator = "getOrNull"
	OptionCombinatorGetOrUndefined OptionCombinator = "getOrUndefined"
	OptionCombinatorGetOrElse      OptionCombinator = "getOrElse"
	OptionCombinatorToArray        OptionCombinator = "toArray"
)

type OptionMatchToCombinatorMatch struct {
	SourceFile     *ast.SourceFile
	Location       core.TextRange
	Transformation *typeparser.PipingFlowTransformation
	Combinator     OptionCombinator
	OnNone         *ast.Node
}

func AnalyzeOptionMatchToCombinator(tp *typeparser.TypeParser, _ *checker.Checker, sf *ast.SourceFile) []OptionMatchToCombinatorMatch {
	if tp == nil || sf == nil {
		return nil
	}

	var matches []OptionMatchToCombinatorMatch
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

			var combinator OptionCombinator
			switch {
			case isIdentityCallback(tp, onSome):
				switch {
				case isNullThunk(tp, onNone):
					combinator = OptionCombinatorGetOrNull
				case isUndefinedThunk(tp, onNone):
					combinator = OptionCombinatorGetOrUndefined
				default:
					// Option.getOrElse infers the onNone result again: its data-last
					// form does not see the contextual type of the result at all, and
					// the data-first form infers through another signature. A
					// contextual type may have shaped the onNone result (a tuple, a
					// literal, a discriminated object), so only results without one
					// are rewritten.
					if optionMatchResultMayBeContextuallyTyped(tp, transformation) {
						continue
					}
					combinator = OptionCombinatorGetOrElse
				}
			case isToArrayHandlers(tp, onNone, onSome):
				combinator = OptionCombinatorToArray
			default:
				continue
			}

			// A curried Option.match cannot infer the element type for an
			// unannotated callback, so its result is unknown and the combinator
			// would change it. The other spellings infer the element type from
			// the subject, so an unknown parameter there is the element type.
			if transformation.Kind() == typeparser.TransformationKindCall {
				if callback := ast.SkipParentheses(onSome); callback.Kind == ast.KindArrowFunction || callback.Kind == ast.KindFunctionExpression {
					parameterType := tp.GetTypeAtLocation(callback.Parameters()[0].Name())
					if parameterType == nil || parameterType.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
						continue
					}
				}
			}

			matches = append(matches, OptionMatchToCombinatorMatch{
				SourceFile:     sf,
				Location:       scanner.GetErrorRangeForNode(sf, transformation.Callee()),
				Transformation: &transformation,
				Combinator:     combinator,
				OnNone:         onNone,
			})
		}
	}
	return matches
}

func optionMatchResultMayBeContextuallyTyped(tp *typeparser.TypeParser, transformation typeparser.PipingFlowTransformation) bool {
	result := optionMatchResultCall(transformation)
	return result == nil || tp.GetContextualType(result, checker.ContextFlagsNone) != nil
}

func optionMatchResultCall(transformation typeparser.PipingFlowTransformation) *ast.Node {
	call := callExpressionOfCallee(transformation.Callee())
	if call == nil {
		return nil
	}
	switch transformation.Kind() {
	case typeparser.TransformationKindDataFirst:
		return call
	case typeparser.TransformationKindCall:
		return callExpressionOfCallee(call)
	case typeparser.TransformationKindPipe, typeparser.TransformationKindPipeable:
		argument := ast.WalkUpParenthesizedExpressions(call)
		pipeCall := argument.Parent
		if pipeCall == nil || pipeCall.Kind != ast.KindCallExpression {
			return nil
		}
		pipe := pipeCall.AsCallExpression()
		if pipe.TypeArguments != nil && len(pipe.TypeArguments.Nodes) > 0 ||
			pipe.Arguments == nil || len(pipe.Arguments.Nodes) == 0 || pipe.Arguments.Nodes[len(pipe.Arguments.Nodes)-1] != argument {
			return nil
		}
		return pipeCall
	default:
		return nil
	}
}

func callExpressionOfCallee(callee *ast.Node) *ast.Node {
	if callee == nil {
		return nil
	}
	callee = ast.WalkUpParenthesizedExpressions(callee)
	call := callee.Parent
	if call == nil || call.Kind != ast.KindCallExpression || call.AsCallExpression().Expression != callee {
		return nil
	}
	return call
}

func isToArrayHandlers(tp *typeparser.TypeParser, onNone *ast.Node, onSome *ast.Node) bool {
	someLiteral := singletonCallbackArrayLiteral(tp, onSome)
	if someLiteral == nil {
		return false
	}
	noneLiteral := emptyArrayThunkLiteral(onNone)
	if noneLiteral == nil {
		return false
	}
	// A tuple contextual type types `[]` and `[x]` as tuples, while
	// Option.toArray always returns an array.
	return isArrayTyped(tp, noneLiteral) && isArrayTyped(tp, someLiteral)
}

func isArrayTyped(tp *typeparser.TypeParser, literal *ast.Node) bool {
	literalType := tp.GetTypeAtLocation(literal)
	return literalType != nil && !checker.IsTupleType(literalType)
}

func hasOnlyTwoPropertyAssignments(node *ast.Node) bool {
	node = ast.SkipParentheses(node)
	if node.Kind != ast.KindObjectLiteralExpression {
		return false
	}
	properties := node.AsObjectLiteralExpression().Properties
	if properties == nil || len(properties.Nodes) != 2 {
		return false
	}
	for _, property := range properties.Nodes {
		if property.Kind != ast.KindPropertyAssignment || property.Name() == nil || property.Name().Kind == ast.KindComputedPropertyName {
			return false
		}
	}
	return true
}

func isNullThunk(tp *typeparser.TypeParser, node *ast.Node) bool {
	if tp.IsNodeDirectReferenceToEffectFunctionModuleApi(ast.SkipParentheses(node), "constNull") {
		return true
	}
	lazy := typeparser.ParseLazyExpression(node, typeparser.LazyExpressionThunk)
	return lazy != nil && lazy.Node().Type() == nil && ast.SkipParentheses(lazy.Expression()).Kind == ast.KindNullKeyword
}

func isUndefinedThunk(tp *typeparser.TypeParser, node *ast.Node) bool {
	if tp.IsNodeDirectReferenceToEffectFunctionModuleApi(ast.SkipParentheses(node), "constUndefined") {
		return true
	}
	lazy := typeparser.ParseLazyExpression(node, typeparser.LazyExpressionThunk)
	return lazy != nil && lazy.Node().Type() == nil && isUndefinedConstant(tp, lazy.Expression())
}

func singletonCallbackArrayLiteral(tp *typeparser.TypeParser, callback *ast.Node) *ast.Node {
	lazy := typeparser.ParseLazyExpression(callback, typeparser.LazyExpressionAtMostOneParameter|typeparser.LazyExpressionAtLeastOneParameter)
	if lazy == nil || lazy.Node().Type() != nil {
		return nil
	}
	parameter := lazy.Params().At(0)
	if !typeparser.IsPlainIdentifierParameter(parameter) || parameter.Type() != nil || parameter.AsParameterDeclaration().QuestionToken != nil {
		return nil
	}
	returned := ast.SkipParentheses(lazy.Expression())
	if returned.Kind != ast.KindArrayLiteralExpression {
		return nil
	}
	elements := returned.AsArrayLiteralExpression().Elements
	if elements == nil || len(elements.Nodes) != 1 {
		return nil
	}
	element := ast.SkipParentheses(elements.Nodes[0])
	if element.Kind != ast.KindIdentifier {
		return nil
	}
	symbol := tp.GetSymbolAtLocation(parameter.Name())
	if symbol == nil || tp.GetSymbolAtLocation(element) != symbol {
		return nil
	}
	return returned
}

func emptyArrayThunkLiteral(node *ast.Node) *ast.Node {
	lazy := typeparser.ParseLazyExpression(node, typeparser.LazyExpressionThunk)
	if lazy == nil || lazy.Node().Type() != nil {
		return nil
	}
	returned := ast.SkipParentheses(lazy.Expression())
	if returned.Kind != ast.KindArrayLiteralExpression {
		return nil
	}
	if elements := returned.AsArrayLiteralExpression().Elements; elements != nil && len(elements.Nodes) > 0 {
		return nil
	}
	return returned
}
