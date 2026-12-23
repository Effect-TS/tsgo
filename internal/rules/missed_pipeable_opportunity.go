package rules

import (
	"strings"

	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"

	"github.com/effect-ts/tsgo/etscore"
)

// MissedPipeableOpportunity detects nested function call chains that can be converted to .pipe() style.
var MissedPipeableOpportunity = rule.Rule{
	Name:            "missedPipeableOpportunity",
	Group:           "style",
	Description:     "Suggests using .pipe() for nested function calls",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes:           []int32{tsdiag.This_nested_call_structure_has_a_pipeable_form_0_pipe_represents_the_same_call_sequence_in_pipe_style_and_may_be_easier_to_read_effect_missedPipeableOpportunity.Code()},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		minArgCount := 2
		effectConfig := ctx.Options
		if effectConfig != nil {
			minArgCount = effectConfig.GetPipeableMinArgCount()
		}

		matches := AnalyzeMissedPipeableOpportunity(ctx.TypeParser, ctx.Checker, ctx.SourceFile, minArgCount)
		diags := make([]*ast.Diagnostic, len(matches))
		for i, m := range matches {
			diags[i] = ctx.NewDiagnostic(
				m.SourceFile,
				m.Location,
				tsdiag.This_nested_call_structure_has_a_pipeable_form_0_pipe_represents_the_same_call_sequence_in_pipe_style_and_may_be_easier_to_read_effect_missedPipeableOpportunity,
				nil,
				m.SubjectText,
			)
		}
		return diags
	},
}

// MissedPipeableOpportunityMatch holds the parsed result needed by both the diagnostic rule
// and the quick-fix for the missedPipeableOpportunity pattern.
type MissedPipeableOpportunityMatch struct {
	SourceFile *ast.SourceFile
	Location   core.TextRange
	// PipeableStartIndex and PipeableEndIndex bound the steps that join the
	// pipe; the steps from PipeableEndIndex up to ReportedCount wrap it.
	PipeableStartIndex int
	PipeableEndIndex   int
	ReportedCount      int
	Flow               *typeparser.PipingFlow
	Node               *ast.Node // The expression replaced by the fix; may be inner to Flow.Node()
	SubjectText        string
}

// AnalyzeMissedPipeableOpportunity finds all nested call chains that can be converted to .pipe() style.
func AnalyzeMissedPipeableOpportunity(tp *typeparser.TypeParser, c *checker.Checker, sf *ast.SourceFile, minArgCount int) []MissedPipeableOpportunityMatch {
	flows := tp.PipingFlows(sf, false)

	var matches []MissedPipeableOpportunityMatch

	for _, flow := range flows.All() {
		// Skip flows with too few transformations
		if flow.Transformations().Len() < minArgCount {
			continue
		}

		reportedCount, reportedNode := reportableTransformationCount(c, flow)
		if reportedNode == nil {
			continue
		}

		runs := safelyPipeableRuns(tp, c, flow)
		for firstPipeableIndex := 0; firstPipeableIndex <= reportedCount; firstPipeableIndex++ {
			run := runs[firstPipeableIndex]
			if run.callCount < minArgCount || !pipeAcceptsStepsAtIndex(tp, flow, firstPipeableIndex, run.length) {
				continue
			}
			if transformationNarrowsInput(c, flow, firstPipeableIndex) {
				continue
			}
			subjectText := trimmedNodeText(sf, flow.TransformationInputNode(firstPipeableIndex))

			matches = append(matches, MissedPipeableOpportunityMatch{
				SourceFile:         sf,
				Location:           scanner.GetErrorRangeForNode(sf, reportedNode),
				Node:               reportedNode,
				PipeableStartIndex: firstPipeableIndex,
				PipeableEndIndex:   firstPipeableIndex + run.length,
				ReportedCount:      reportedCount,
				Flow:               flow,
				SubjectText:        subjectText,
			})

			// Found and reported a valid segment, move past it (no overlapping diagnostics)
			break
		}
	}

	return matches
}

type safelyPipeableRun struct {
	length    int
	callCount int
}

func safelyPipeableRuns(tp *typeparser.TypeParser, c *checker.Checker, flow *typeparser.PipingFlow) []safelyPipeableRun {
	transformationCount := flow.Transformations().Len()
	runs := make([]safelyPipeableRun, transformationCount+1)
	for i := transformationCount - 1; i >= 0; i-- {
		t := flow.Transformations().At(i)
		if t.Kind() == typeparser.TransformationKindCallWithOptionals || !tp.IsSafelyPipeableCallee(t.Callee()) || isOverloadedPointFreeCall(tp, c, t) ||
			dualCallChangesWhenPiped(flow, i) || losesNonEmptyArrayLiteral(tp, t) ||
			(runs[i+1].length > 0 && losesArrayElementInference(tp, t)) {
			continue
		}
		next := runs[i+1]
		if next.length > 0 && dataFirstArgumentsChangeWhenPiped(tp, c, flow.Transformations().At(i+1)) {
			next = safelyPipeableRun{}
		}
		runs[i] = safelyPipeableRun{length: next.length + 1, callCount: next.callCount}
		if isNestedCallTransformation(t.Kind()) {
			runs[i].callCount++
		}
	}
	return runs
}

// Currying a data-first call can make a later generic iterable consumer infer
// never from an empty-array branch before it sees the other union members.
func losesArrayElementInference(tp *typeparser.TypeParser, step typeparser.PipingFlowTransformation) bool {
	if step.Kind() != typeparser.TransformationKindDataFirst {
		return false
	}
	out := step.OutType()
	if out == nil || out.Flags()&checker.TypeFlagsUnion == 0 {
		return false
	}
	for _, member := range out.Types() {
		if elem := tp.ArrayType(member); elem != nil && elem.Flags()&checker.TypeFlagsNever != 0 {
			return true
		}
	}
	return false
}

// losesNonEmptyArrayLiteral reports whether the dataFirst step t returns a
// non-empty array that its pipe form could widen. In
// `Array.appendAll(self, [0])` and `Array.flatMap(self, (n) => [n])` the
// non-empty data-first overload types the literal as a non-empty tuple, but the
// pipeable overload infers `number[]` from the literal, so the result becomes a
// plain array.
func losesNonEmptyArrayLiteral(tp *typeparser.TypeParser, t typeparser.PipingFlowTransformation) bool {
	if t.Kind() != typeparser.TransformationKindDataFirst || !isNonEmptyArrayType(t.OutType()) {
		return false
	}
	for _, arg := range t.Args().All() {
		literal := arg
		if callback := typeparser.ParseLazyExpression(arg, typeparser.LazyExpressionAllowMultiStatementBlock); callback != nil {
			literal = callback.Expression()
		}
		literal = ast.SkipParentheses(literal)
		if literal.Kind != ast.KindArrayLiteralExpression {
			continue
		}
		if literalType := tp.GetTypeAtLocation(literal); literalType != nil && checker.IsTupleType(literalType) {
			return true
		}
	}
	return false
}

// isNonEmptyArrayType reports whether t is a tuple with a required first
// element and any number of further ones, as in `[A, ...A[]]`.
func isNonEmptyArrayType(t *checker.Type) bool {
	return t != nil && checker.IsTupleType(t) && tupleHasVariableElement(t) &&
		t.TargetTupleType().ElementFlags()[0]&checker.ElementFlagsRequired != 0
}

// isNestedCallTransformation reports whether a step of kind is a call not
// already in a pipe: a unary or curried call, `f(x)` or `Effect.map(f)(x)`, or
// a dual applied to its data first or last, `Effect.map(x, f)` or
// `Layer.effect(Tag, x)`. These are the steps the rule counts.
func isNestedCallTransformation(kind typeparser.TransformationKind) bool {
	switch kind {
	case typeparser.TransformationKindCall, typeparser.TransformationKindDataFirst, typeparser.TransformationKindDataLast:
		return true
	}
	return false
}

// dualCallChangesWhenPiped reports whether the dataFirst or dataLast step at
// index would mean something else in a pipe. The pipe form drops explicit type
// arguments, as in `Option.flatMap<A, B>(self, f)`, which the data-first and
// pipeable overloads do not share. A data-last step evaluates its own
// arguments before its input, so `Inner(a(), x())` piped as
// `x().pipe(Inner(a()))` would run x() first; such a step is only piped when
// its arguments have no side effects.
func dualCallChangesWhenPiped(flow *typeparser.PipingFlow, index int) bool {
	t := flow.Transformations().At(index)
	if t.Kind() != typeparser.TransformationKindDataFirst && t.Kind() != typeparser.TransformationKindDataLast {
		return false
	}
	call := transformationCall(flow, index)
	if call == nil || len(call.TypeArguments()) > 0 {
		return true
	}
	if t.Kind() == typeparser.TransformationKindDataLast {
		for _, arg := range t.Args().All() {
			if !isSideEffectFree(arg) {
				return true
			}
		}
	}
	return false
}

// dataFirstArgumentsChangeWhenPiped reports whether the dataFirst step t could
// get other arguments when it follows another step in a pipe. In
// `B(A(x, a), b)`, b is evaluated after A runs, but in `x.pipe(A(a), B(b))`
// it is evaluated before, so b() or a variable that A's callback reassigns
// would change. Such a step can only start a pipe, where its arguments keep
// their order.
func dataFirstArgumentsChangeWhenPiped(tp *typeparser.TypeParser, c *checker.Checker, t typeparser.PipingFlowTransformation) bool {
	if t.Kind() != typeparser.TransformationKindDataFirst {
		return false
	}
	for _, arg := range t.Args().All() {
		if !hasFixedValue(tp, c, arg) {
			return true
		}
	}
	return false
}

// hasFixedValue reports whether evaluating node runs no code of the program
// and gives the same value whenever it runs: a literal, a function expression,
// a name the program cannot reassign or the member of a namespace with such a
// name, or an object literal of these.
func hasFixedValue(tp *typeparser.TypeParser, c *checker.Checker, node *ast.Node) bool {
	node = ast.SkipParentheses(node)
	switch node.Kind {
	case ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindNoSubstitutionTemplateLiteral,
		ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword, ast.KindArrowFunction, ast.KindFunctionExpression:
		return true
	case ast.KindIdentifier:
		return isFixedBinding(c, tp.GetSymbolAtLocation(node))
	case ast.KindPropertyAccessExpression:
		if node.Flags&ast.NodeFlagsOptionalChain != 0 || !ast.IsEntityNameExpression(node.Expression()) {
			return false
		}
		namespace := resolveAliasedSymbol(c, tp.GetSymbolAtLocation(node.Expression()))
		return namespace != nil && ast.TSGetSymbolFlags(namespace)&(ast.SymbolFlagsValueModule|ast.SymbolFlagsNamespaceModule) != 0 &&
			isFixedBinding(c, tp.GetSymbolAtLocation(node.Name()))
	case ast.KindObjectLiteralExpression:
		for _, property := range node.AsObjectLiteralExpression().Properties.Nodes {
			if property.Name() != nil && ast.IsComputedPropertyName(property.Name()) {
				return false
			}
			switch property.Kind {
			case ast.KindPropertyAssignment:
				if !hasFixedValue(tp, c, property.Initializer()) {
					return false
				}
			case ast.KindShorthandPropertyAssignment:
				if !isFixedBinding(c, c.GetShorthandAssignmentValueSymbol(property)) {
					return false
				}
			case ast.KindMethodDeclaration:
			default:
				return false
			}
		}
		return true
	}
	return false
}

// isFixedBinding reports whether symbol, after following imports, is a
// binding TypeScript does not let the program reassign: a const, a function,
// a class, an enum or a namespace.
func isFixedBinding(c *checker.Checker, symbol *ast.Symbol) bool {
	symbol = resolveAliasedSymbol(c, symbol)
	if symbol == nil {
		return false
	}
	if ast.TSGetSymbolFlags(symbol)&(ast.SymbolFlagsFunction|ast.SymbolFlagsClass|ast.SymbolFlagsEnum|ast.SymbolFlagsValueModule) != 0 {
		return true
	}
	return checker.Checker_isConstantVariable(c, symbol)
}

// isSideEffectFree reports whether evaluating node runs no code of the
// program: a name, a property access on one (getters aside), a literal or a
// function expression.
func isSideEffectFree(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindIdentifier, ast.KindThisKeyword, ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral,
		ast.KindNoSubstitutionTemplateLiteral, ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword,
		ast.KindArrowFunction, ast.KindFunctionExpression:
		return true
	case ast.KindPropertyAccessExpression, ast.KindParenthesizedExpression:
		return isSideEffectFree(node.Expression())
	}
	return false
}

// transformationCall returns the call expression of the step at index when
// its input is one of the call's arguments: a call, dataFirst, dataLast or
// callWithOptionals step. The flow API does not expose a step's call
// expression (see "Known gaps" in docs/agents/piping-flows.md), so it is found
// from its input.
func transformationCall(flow *typeparser.PipingFlow, index int) *ast.Node {
	input := flow.TransformationInputNode(index)
	if input == nil {
		return nil
	}
	call := ast.WalkUpParenthesizedExpressions(input.Parent)
	if call == nil || !ast.IsCallExpression(call) {
		return nil
	}
	return call
}

// isOverloadedPointFreeCall reports whether t is a call with no arguments of
// its own to a callee with several call signatures, as in `jsonOf(schema)`.
// The direct call picks the overload that fits its argument, but the pipe form
// passes the callee as a value and TypeScript infers from its last overload,
// so `schema.pipe(jsonOf)` may fail to type-check or widen the result. A call
// with arguments of its own, such as `Effect.map(f)(self)`, is not checked:
// the pipe takes the function that call returns.
func isOverloadedPointFreeCall(tp *typeparser.TypeParser, c *checker.Checker, t typeparser.PipingFlowTransformation) bool {
	if t.Kind() != typeparser.TransformationKindCall || t.Args().Len() != 0 {
		return false
	}
	calleeType := tp.GetTypeAtLocation(t.Callee())
	return calleeType != nil && len(c.GetSignaturesOfType(calleeType, checker.SignatureKindCall)) > 1
}

// pipeAcceptsStepsAtIndex checks if the type at a given index in a flow has a
// pipe that takes stepCount function arguments (see PipeAcceptsFunctions).
// Index 0 = subject, index > 0 = transformations[index - 1].outType
func pipeAcceptsStepsAtIndex(tp *typeparser.TypeParser, flow *typeparser.PipingFlow, index int, stepCount int) bool {
	if index == 0 {
		if tp.LiteralCannotBePipeable(flow.Subject().Node()) {
			return false
		}
		subjectType := flow.Subject().OutType()
		if subjectType == nil {
			return false
		}
		return tp.PipeAcceptsFunctions(subjectType, stepCount)
	}

	t := flow.Transformations().At(index - 1)
	if t.OutType() == nil {
		return false
	}
	return tp.PipeAcceptsFunctions(t.OutType(), stepCount)
}

// transformationNarrowsInput reports whether the step at index is a call to
// a type predicate or assertion function on a narrowable reference, as in
// `assert(Result.isFailure(result))`. TypeScript narrows only on that direct
// call, so a pipe starting at that step, `result.pipe(Result.isFailure,
// assert)`, would lose the narrowing.
func transformationNarrowsInput(c *checker.Checker, flow *typeparser.PipingFlow, index int) bool {
	input := flow.TransformationInputNode(index)
	if input == nil || !isNarrowableReference(input) {
		return false
	}
	call := transformationCall(flow, index)
	if call == nil {
		return false
	}
	signature := c.GetResolvedSignature(call)
	return signature != nil && c.GetTypePredicateOfSignature(signature) != nil
}

// isNarrowableReference mirrors the binder's isNarrowableReference: the
// expressions that control flow analysis can narrow.
func isNarrowableReference(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindIdentifier, ast.KindThisKeyword, ast.KindSuperKeyword, ast.KindMetaProperty:
		return true
	case ast.KindPropertyAccessExpression, ast.KindParenthesizedExpression, ast.KindNonNullExpression:
		return isNarrowableReference(node.Expression())
	case ast.KindElementAccessExpression:
		access := node.AsElementAccessExpression()
		return ast.IsStringOrNumericLiteralLike(access.ArgumentExpression) ||
			ast.IsEntityNameExpression(access.ArgumentExpression) && isNarrowableReference(access.Expression)
	case ast.KindBinaryExpression:
		binary := node.AsBinaryExpression()
		return binary.OperatorToken.Kind == ast.KindCommaToken && isNarrowableReference(binary.Right) ||
			ast.IsAssignmentOperator(binary.OperatorToken.Kind) && ast.IsLeftHandSideExpression(binary.Left)
	}
	return false
}

// reportableTransformationCount returns how many leading transformations of
// the flow may be reported, and the expression they produce. Flows whose
// output is callable are not reported; when that output comes after a
// callWithOptionals step, the flow is cut before that step instead, as it
// cannot join a pipe anyway. It returns a nil node when nothing is reportable.
func reportableTransformationCount(c *checker.Checker, flow *typeparser.PipingFlow) (int, *ast.Node) {
	count := flow.Transformations().Len()
	node := flow.Node()
	for count > 0 {
		outType := flow.Transformations().At(count - 1).OutType()
		if outType == nil || len(c.GetSignaturesOfType(outType, checker.SignatureKindCall)) == 0 {
			return count, node
		}
		count--
		for count >= 0 && flow.Transformations().At(count).Kind() != typeparser.TransformationKindCallWithOptionals {
			count--
		}
		if count < 0 {
			return 0, nil
		}
		node = flow.TransformationInputNode(count)
		if node == nil {
			return 0, nil
		}
	}
	return 0, nil
}

// trimmedNodeText extracts the source text of a node, trimmed of leading trivia.
func trimmedNodeText(sf *ast.SourceFile, node *ast.Node) string {
	if node == nil || sf == nil {
		return ""
	}
	text := sf.Text()
	pos := scanner.GetTokenPosOfNode(node, sf, false)
	end := node.End()
	if pos >= 0 && end >= pos && end <= len(text) {
		return strings.TrimSpace(text[pos:end])
	}
	return ""
}
