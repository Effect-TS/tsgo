package rules

import (
	"math"
	"sort"

	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/jsnum"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

var PreferEffectNumber = rule.Rule{
	Name:            "preferEffectNumber",
	Group:           "effectNative",
	Description:     "Suggests effect/Number APIs for hand-written numeric code: clamp, round, sums and products, steps, comparators, range checks and safe division",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes:           []int32{tsdiag.Consider_0_instead_of_1_2_effect_preferEffectNumber.Code()},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		matches := AnalyzePreferEffectNumber(ctx.TypeParser, ctx.Checker, ctx.SourceFile)
		diags := make([]*ast.Diagnostic, len(matches))
		for i, match := range matches {
			api, native, caveat := preferEffectNumberMessageArgs(ctx.TypeParser, match)
			diags[i] = ctx.NewDiagnostic(ctx.SourceFile, match.Location, tsdiag.Consider_0_instead_of_1_2_effect_preferEffectNumber, nil, api, native, caveat)
		}
		return diags
	},
}

type PreferEffectNumberShape uint8

const (
	PreferEffectNumberClamp PreferEffectNumberShape = iota
	PreferEffectNumberRound
	PreferEffectNumberSumAll
	PreferEffectNumberMultiplyAll
	PreferEffectNumberIncrement
	PreferEffectNumberDecrement
	PreferEffectNumberOrder
	PreferEffectNumberBetween
	PreferEffectNumberDivide
	PreferEffectNumberUnchangedStep
	PreferEffectNumberExtremeMin
	PreferEffectNumberExtremeMax
	PreferEffectNumberParse
)

type PreferEffectNumberMatch struct {
	Shape    PreferEffectNumberShape
	Location core.TextRange
	Node     *ast.Node
	Flow     *typeparser.PipingFlow
	Index    int
	Untyped  bool

	Clamp    *PreferEffectNumberClampOperands
	Round    *PreferEffectNumberRoundOperands
	Callback *PreferEffectNumberCallback
	Between  *PreferEffectNumberBetweenOperands
	Divide   *PreferEffectNumberDivideOperands

	ReducedArray *ast.Node
}

type PreferEffectNumberClampOperands struct {
	InnerIsMax             bool
	Inner                  [2]*ast.Node
	OuterBound             *ast.Node
	OuterBoundIsPipedInput bool
}

type PreferEffectNumberRoundOperands struct {
	Value              *ast.Node
	ValueIsRightFactor bool
	Precision          PreferEffectNumberPrecision
}

type PreferEffectNumberPrecision interface{ isPreferEffectNumberPrecision() }

type PreferEffectNumberConstantPrecision struct{ Digits int }

type PreferEffectNumberExponentPrecision struct{ Exponent *ast.Node }

func (PreferEffectNumberConstantPrecision) isPreferEffectNumberPrecision() {}
func (PreferEffectNumberExponentPrecision) isPreferEffectNumberPrecision() {}

type PreferEffectNumberCallback struct {
	IsStepSubject bool
	ArgIndex      int
	Descending    bool
}

type PreferEffectNumberBetweenOperands struct {
	Value, Minimum, Maximum *ast.Node
	Negated                 bool
}

type PreferEffectNumberDivideOperands struct {
	Dividend, Divisor, Fallback *ast.Node
}

func AnalyzePreferEffectNumber(tp *typeparser.TypeParser, c *checker.Checker, sf *ast.SourceFile) []PreferEffectNumberMatch {
	a := &preferEffectNumberAnalyzer{tp: tp, checker: c, sf: sf}
	a.analyzeFlows()
	a.analyzeExpressions()
	sort.SliceStable(a.matches, func(i, j int) bool { return a.matches[i].Location.Pos() < a.matches[j].Location.Pos() })
	return a.matches
}

type preferEffectNumberAnalyzer struct {
	tp      *typeparser.TypeParser
	checker *checker.Checker
	sf      *ast.SourceFile
	matches []PreferEffectNumberMatch
}

func (a *preferEffectNumberAnalyzer) add(match PreferEffectNumberMatch) {
	match.Location = scanner.GetErrorRangeForNode(a.sf, match.Node)
	a.matches = append(a.matches, match)
}

func (a *preferEffectNumberAnalyzer) analyzeFlows() {
	for _, flow := range a.tp.PipingFlows(a.sf, true).All() {
		for index, step := range flow.Transformations().All() {
			a.matchNumClamp(flow, index, step)
			a.matchArrReduce(flow, index, step)
			a.matchCallbacks(flow, index, step)
		}
		a.matchParse(flow)
	}
}

func nodeApplyingStepsThrough(flow *typeparser.PipingFlow, index int) *ast.Node {
	if index+1 < flow.Transformations().Len() {
		if input := flow.TransformationInputNode(index + 1); input != nil {
			return input
		}
	}
	return flow.Node()
}

func (a *preferEffectNumberAnalyzer) isNumMinMax(step typeparser.PipingFlowTransformation) (isMax bool, ok bool) {
	if step.Args().Len() != 1 {
		return false, false
	}
	switch {
	case a.tp.IsNodeReferenceToEffectNumberModuleApi(step.Callee(), "max"):
		return true, true
	case a.tp.IsNodeReferenceToEffectNumberModuleApi(step.Callee(), "min"):
		return false, true
	}
	return false, false
}

func (a *preferEffectNumberAnalyzer) matchNumClamp(flow *typeparser.PipingFlow, index int, step typeparser.PipingFlowTransformation) {
	outerIsMax, ok := a.isNumMinMax(step)
	if !ok {
		return
	}
	inner := a.tp.LongestPipingFlowAt(ast.SkipParentheses(step.Args().At(0)), true)
	if inner == nil {
		return
	}
	innerIsMax := false
	if !inner.MatchesExactly(func(typeparser.PipingFlowSubject) bool { return true }, func(t typeparser.PipingFlowTransformation) bool {
		isMax, ok := a.isNumMinMax(t)
		innerIsMax = isMax
		return ok && isMax != outerIsMax
	}) {
		return
	}
	operands := [2]*ast.Node{inner.TransformationInputNode(0), inner.Transformations().At(0).Args().At(0)}
	if operands[0] == nil || operands[1] == nil {
		return
	}
	outerBound := flow.TransformationInputNode(index)
	if a.isEmptyClampRange(innerIsMax, operands, outerBound) {
		return
	}
	node := nodeApplyingStepsThrough(flow, index)
	untyped, ok := a.numericOperands(operands[0], operands[1])
	if !ok {
		return
	}
	boundOk, boundUntyped := a.numericType(flow.TransformationInputType(index), node)
	if !boundOk {
		return
	}
	clamp := &PreferEffectNumberClampOperands{InnerIsMax: innerIsMax, Inner: operands, OuterBound: outerBound}
	if outerBound == nil {
		clamp.OuterBound, clamp.OuterBoundIsPipedInput = flow.Node(), true
	}
	a.add(PreferEffectNumberMatch{
		Shape:   PreferEffectNumberClamp,
		Node:    node,
		Flow:    flow,
		Index:   index,
		Untyped: untyped || boundUntyped,
		Clamp:   clamp,
	})
}

func (a *preferEffectNumberAnalyzer) isEmptyClampRange(innerIsMax bool, operands [2]*ast.Node, outerBound *ast.Node) bool {
	outer, ok := numericLiteralValue(outerBound)
	if !ok {
		return false
	}
	first, firstOk := numericLiteralValue(operands[0])
	second, secondOk := numericLiteralValue(operands[1])
	if firstOk == secondOk {
		return false
	}
	inner := first
	if secondOk {
		inner = second
	}
	minimum, maximum := outer, inner
	if innerIsMax {
		minimum, maximum = inner, outer
	}
	return minimum > maximum
}

func (a *preferEffectNumberAnalyzer) matchArrReduce(flow *typeparser.PipingFlow, index int, step typeparser.PipingFlowTransformation) {
	if step.Args().Len() != 2 || !a.tp.IsNodeReferenceToEffectArrayModuleApi(step.Callee(), "reduce") {
		return
	}
	shape, untyped, ok := a.sumOrProductReduce(step.Args().At(0), step.Args().At(1))
	if !ok {
		return
	}
	node := nodeApplyingStepsThrough(flow, index)
	a.add(PreferEffectNumberMatch{
		Shape:   shape,
		Node:    node,
		Flow:    flow,
		Index:   index,
		Untyped: untyped || ast.IsInJSFile(node),
	})
}

func (a *preferEffectNumberAnalyzer) sumOrProductReduce(start *ast.Node, reducer *ast.Node) (PreferEffectNumberShape, bool, bool) {
	var operator ast.Kind
	untyped := false
	reducer = ast.SkipParentheses(reducer)
	switch {
	case a.tp.IsNodeReferenceToEffectNumberModuleApi(reducer, "sum"):
		operator = ast.KindPlusToken
	case a.tp.IsNodeReferenceToEffectNumberModuleApi(reducer, "multiply"):
		operator = ast.KindAsteriskToken
	default:
		lazy := typeparser.ParseLazyExpression(reducer, typeparser.LazyExpressionNone)
		if lazy == nil || lazy.Params().Len() != 2 {
			return 0, false, false
		}
		left, right := lazy.Params().At(0), lazy.Params().At(1)
		if !isPlainCallbackParameter(left) || !isPlainCallbackParameter(right) {
			return 0, false, false
		}
		body := ast.SkipParentheses(lazy.Expression())
		if body == nil || body.Kind != ast.KindBinaryExpression {
			return 0, false, false
		}
		binary := body.AsBinaryExpression()
		operator = binary.OperatorToken.Kind
		if operator != ast.KindPlusToken && operator != ast.KindAsteriskToken {
			return 0, false, false
		}
		first, second := ast.SkipParentheses(binary.Left), ast.SkipParentheses(binary.Right)
		inOrder := a.refersToParameter(first, left) && a.refersToParameter(second, right)
		swapped := a.refersToParameter(first, right) && a.refersToParameter(second, left)
		if !inOrder && !swapped {
			return 0, false, false
		}
		for _, parameter := range []*ast.Node{left, right} {
			ok, isUntyped := a.numericOperand(parameter.Name())
			if !ok {
				return 0, false, false
			}
			untyped = untyped || isUntyped
		}
	}
	value, ok := a.tp.EvaluateConstantNumber(start, start)
	if !ok {
		return 0, false, false
	}
	if operator == ast.KindPlusToken && value == 0 && !math.Signbit(value) {
		return PreferEffectNumberSumAll, untyped, true
	}
	if operator == ast.KindAsteriskToken && value == 1 {
		return PreferEffectNumberMultiplyAll, untyped, true
	}
	return 0, false, false
}

func (a *preferEffectNumberAnalyzer) matchCallbacks(flow *typeparser.PipingFlow, index int, step typeparser.PipingFlowTransformation) {
	for argIndex, argument := range step.Args().All() {
		a.matchCallback(flow, index, step, PreferEffectNumberCallback{ArgIndex: argIndex}, argument)
	}
	if index == 0 && step.Kind() == typeparser.TransformationKindCall && step.Args().Len() == 0 {
		a.matchCallback(flow, index, step, PreferEffectNumberCallback{IsStepSubject: true}, flow.Subject().Node())
	}
}

func (a *preferEffectNumberAnalyzer) matchCallback(flow *typeparser.PipingFlow, index int, step typeparser.PipingFlowTransformation, position PreferEffectNumberCallback, callback *ast.Node) {
	callback = ast.SkipParentheses(callback)
	if callback == nil || callback.Kind != ast.KindArrowFunction && callback.Kind != ast.KindFunctionExpression {
		return
	}
	lazy := typeparser.ParseLazyExpression(callback, typeparser.LazyExpressionNone)
	if lazy == nil {
		return
	}
	body := ast.SkipParentheses(lazy.Expression())
	if body == nil {
		return
	}
	var shape PreferEffectNumberShape
	parameters := lazy.Params()
	switch parameters.Len() {
	case 1:
		parameter := parameters.At(0)
		if !isPlainCallbackParameter(parameter) {
			return
		}
		var ok bool
		shape, ok = a.stepShape(body, parameter)
		if !ok {
			return
		}
	case 2:
		left, right := parameters.At(0), parameters.At(1)
		if !isPlainCallbackParameter(left) || !isPlainCallbackParameter(right) || body.Kind != ast.KindBinaryExpression ||
			body.AsBinaryExpression().OperatorToken.Kind != ast.KindMinusToken {
			return
		}
		binary := body.AsBinaryExpression()
		first, second := ast.SkipParentheses(binary.Left), ast.SkipParentheses(binary.Right)
		switch {
		case a.refersToParameter(first, left) && a.refersToParameter(second, right):
		case a.refersToParameter(first, right) && a.refersToParameter(second, left):
			position.Descending = true
		default:
			return
		}
		callee := step.Callee()
		if !a.tp.IsNativeArrayMethodReference(callee, "sort") && !a.tp.IsNativeArrayMethodReference(callee, "toSorted") &&
			!a.tp.IsNodeReferenceToEffectArrayModuleApi(callee, "sort") {
			return
		}
		shape = PreferEffectNumberOrder
	default:
		return
	}
	untyped := false
	for _, parameter := range parameters.All() {
		ok, isUntyped := a.numericOperand(parameter.Name())
		if !ok {
			return
		}
		untyped = untyped || isUntyped
	}
	a.add(PreferEffectNumberMatch{
		Shape:    shape,
		Node:     callback,
		Flow:     flow,
		Index:    index,
		Untyped:  untyped,
		Callback: &position,
	})
}

func (a *preferEffectNumberAnalyzer) stepShape(body *ast.Node, parameter *ast.Node) (PreferEffectNumberShape, bool) {
	switch body.Kind {
	case ast.KindBinaryExpression:
		binary := body.AsBinaryExpression()
		if !a.refersToParameter(ast.SkipParentheses(binary.Left), parameter) || !isUnsignedNumericLiteral(binary.Right, 1) {
			return 0, false
		}
		switch binary.OperatorToken.Kind {
		case ast.KindPlusToken:
			return PreferEffectNumberIncrement, true
		case ast.KindMinusToken, ast.KindMinusEqualsToken:
			return PreferEffectNumberDecrement, true
		}
	case ast.KindPrefixUnaryExpression:
		prefix := body.AsPrefixUnaryExpression()
		if !a.refersToParameter(ast.SkipParentheses(prefix.Operand), parameter) {
			return 0, false
		}
		switch prefix.Operator {
		case ast.KindPlusPlusToken:
			return PreferEffectNumberIncrement, true
		case ast.KindMinusMinusToken:
			return PreferEffectNumberDecrement, true
		}
	case ast.KindPostfixUnaryExpression:
		postfix := body.AsPostfixUnaryExpression()
		if postfix.Operator == ast.KindPlusPlusToken && a.refersToParameter(ast.SkipParentheses(postfix.Operand), parameter) {
			return PreferEffectNumberUnchangedStep, true
		}
	}
	return 0, false
}

func (a *preferEffectNumberAnalyzer) matchParse(flow *typeparser.PipingFlow) {
	if flow.FindTransformationSequences(a.isConversion, a.isNaNCheck).Len() > 0 ||
		flow.MatchesPrefix(a.isParsedConstSubject, a.isNaNCheck) {
		a.add(PreferEffectNumberMatch{Shape: PreferEffectNumberParse, Node: flow.Node(), Flow: flow})
	}
}

func (a *preferEffectNumberAnalyzer) isGlobalFunction(node *ast.Node, name string) bool {
	global := a.tp.ResolveToGlobalSymbol(a.tp.GetSymbolAtLocation(node))
	return global != nil && global == a.checker.ResolveName(name, nil, ast.SymbolFlagsValue, false)
}

func (a *preferEffectNumberAnalyzer) isConversion(step typeparser.PipingFlowTransformation) bool {
	callee := step.Callee()
	return step.Args().Len() == 0 &&
		(a.isGlobalFunction(callee, "Number") || a.isGlobalFunction(callee, "parseFloat") ||
			a.tp.IsNodeReferenceToGlobalMember(callee, "Number", "parseFloat"))
}

func (a *preferEffectNumberAnalyzer) isNaNCheck(step typeparser.PipingFlowTransformation) bool {
	callee := step.Callee()
	return step.Args().Len() == 0 &&
		(a.isGlobalFunction(callee, "isNaN") || a.tp.IsNodeReferenceToGlobalMember(callee, "Number", "isNaN"))
}

func (a *preferEffectNumberAnalyzer) isParsedConstSubject(subject typeparser.PipingFlowSubject) bool {
	node := ast.SkipParentheses(subject.Node())
	if node == nil || node.Kind != ast.KindIdentifier {
		return false
	}
	symbol := a.tp.GetSymbolAtLocation(node)
	if symbol == nil {
		return false
	}
	declaration := ast.TSGetSymbolValueDeclaration(symbol)
	if declaration == nil || declaration.Kind != ast.KindVariableDeclaration || declaration.Parent == nil ||
		declaration.Parent.Kind != ast.KindVariableDeclarationList || declaration.Parent.Flags&ast.NodeFlagsConst == 0 {
		return false
	}
	initializer := declaration.AsVariableDeclaration().Initializer
	if initializer == nil {
		return false
	}
	conversion := a.tp.LongestPipingFlowAt(initializer, true)
	if conversion == nil || conversion.Transformations().Len() == 0 {
		return false
	}
	return a.isConversion(conversion.Transformations().At(conversion.Transformations().Len() - 1))
}

func (a *preferEffectNumberAnalyzer) analyzeExpressions() {
	var walk ast.Visitor
	walk = func(node *ast.Node) bool {
		if ast.IsTypeNode(node) {
			if ast.IsExpressionWithTypeArgumentsInClassExtendsClause(node) {
				walk(node.Expression())
			}
			return false
		}
		switch node.Kind {
		case ast.KindCallExpression:
			a.matchMathCall(node)
			a.matchNativeReduce(node)
		case ast.KindBinaryExpression:
			a.matchRound(node)
			a.matchBetween(node)
		case ast.KindConditionalExpression:
			a.matchDivide(node)
		}
		//ets:ast-walk finds rest-parameter Math.min/Math.max calls, overloaded two-argument native reduce calls, and rounding, range-check and zero-check binary or conditional expressions; none of them become piping-flow steps
		node.ForEachChild(walk)
		return false
	}
	walk(a.sf.AsNode())
}

func (a *preferEffectNumberAnalyzer) mathMinMax(node *ast.Node) (call *ast.CallExpression, isMax bool, ok bool) {
	node = ast.SkipParentheses(node)
	if node == nil || node.Kind != ast.KindCallExpression {
		return nil, false, false
	}
	call = node.AsCallExpression()
	switch {
	case a.tp.IsNodeReferenceToGlobalMember(call.Expression, "Math", "max"):
		return call, true, true
	case a.tp.IsNodeReferenceToGlobalMember(call.Expression, "Math", "min"):
		return call, false, true
	}
	return nil, false, false
}

func (a *preferEffectNumberAnalyzer) matchMathCall(node *ast.Node) {
	call, outerIsMax, ok := a.mathMinMax(node)
	if !ok || call.Arguments == nil {
		return
	}
	arguments := call.Arguments.Nodes
	if len(arguments) == 1 && arguments[0].Kind == ast.KindSpreadElement {
		shape := PreferEffectNumberExtremeMin
		if outerIsMax {
			shape = PreferEffectNumberExtremeMax
		}
		a.add(PreferEffectNumberMatch{Shape: shape, Node: node})
		return
	}
	if len(arguments) != 2 || arguments[0].Kind == ast.KindSpreadElement || arguments[1].Kind == ast.KindSpreadElement {
		return
	}
	innerIndex := -1
	var inner *ast.CallExpression
	for i, argument := range arguments {
		candidate, innerIsMax, ok := a.mathMinMax(argument)
		if !ok || innerIsMax == outerIsMax || candidate.Arguments == nil || len(candidate.Arguments.Nodes) != 2 ||
			candidate.Arguments.Nodes[0].Kind == ast.KindSpreadElement || candidate.Arguments.Nodes[1].Kind == ast.KindSpreadElement {
			continue
		}
		if inner != nil {
			return
		}
		innerIndex, inner = i, candidate
	}
	if inner == nil {
		return
	}
	operands := [2]*ast.Node{inner.Arguments.Nodes[0], inner.Arguments.Nodes[1]}
	outerBound := arguments[1-innerIndex]
	if a.isEmptyClampRange(!outerIsMax, operands, outerBound) {
		return
	}
	untyped, ok := a.numericOperands(operands[0], operands[1], outerBound)
	if !ok {
		return
	}
	a.add(PreferEffectNumberMatch{
		Shape:   PreferEffectNumberClamp,
		Node:    node,
		Untyped: untyped,
		Clamp:   &PreferEffectNumberClampOperands{InnerIsMax: !outerIsMax, Inner: operands, OuterBound: outerBound},
	})
}

func (a *preferEffectNumberAnalyzer) matchNativeReduce(node *ast.Node) {
	call := node.AsCallExpression()
	if ast.IsOptionalChain(node) || call.Arguments == nil || len(call.Arguments.Nodes) != 2 ||
		call.Expression.Kind != ast.KindPropertyAccessExpression ||
		!a.tp.IsNativeArrayMethodReference(call.Expression, "reduce") {
		return
	}
	shape, untyped, ok := a.sumOrProductReduce(call.Arguments.Nodes[1], call.Arguments.Nodes[0])
	if !ok {
		return
	}
	a.add(PreferEffectNumberMatch{
		Shape:        shape,
		Node:         node,
		Untyped:      untyped || ast.IsInJSFile(node),
		ReducedArray: call.Expression.Expression(),
	})
}

func (a *preferEffectNumberAnalyzer) matchRound(node *ast.Node) {
	binary := node.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindSlashToken {
		return
	}
	rounded := a.tp.LongestPipingFlowAt(ast.SkipParentheses(binary.Left), true)
	if rounded == nil || !rounded.MatchesExactly(func(typeparser.PipingFlowSubject) bool { return true }, func(t typeparser.PipingFlowTransformation) bool {
		return t.Args().Len() == 0 && a.tp.IsNodeReferenceToGlobalMember(t.Callee(), "Math", "round")
	}) {
		return
	}
	product := ast.SkipParentheses(rounded.TransformationInputNode(0))
	if product == nil || product.Kind != ast.KindBinaryExpression || product.AsBinaryExpression().OperatorToken.Kind != ast.KindAsteriskToken {
		return
	}
	divisor, ok := a.powerOfTen(binary.Right)
	if !ok {
		return
	}
	factors := product.AsBinaryExpression()
	for _, candidate := range []struct {
		value, scale *ast.Node
		right        bool
	}{{factors.Left, factors.Right, false}, {factors.Right, factors.Left, true}} {
		scale, ok := a.powerOfTen(candidate.scale)
		if !ok || !a.samePrecision(scale, divisor) {
			continue
		}
		operands := []*ast.Node{candidate.value}
		if exponent, ok := scale.(PreferEffectNumberExponentPrecision); ok {
			operands = append(operands, exponent.Exponent)
		}
		untyped, ok := a.numericOperands(operands...)
		if !ok {
			return
		}
		a.add(PreferEffectNumberMatch{
			Shape:   PreferEffectNumberRound,
			Node:    node,
			Untyped: untyped,
			Round:   &PreferEffectNumberRoundOperands{Value: candidate.value, ValueIsRightFactor: candidate.right, Precision: scale},
		})
		return
	}
}

func (a *preferEffectNumberAnalyzer) powerOfTen(node *ast.Node) (PreferEffectNumberPrecision, bool) {
	node = ast.SkipParentheses(node)
	var exponent *ast.Node
	switch {
	case node.Kind == ast.KindBinaryExpression && node.AsBinaryExpression().OperatorToken.Kind == ast.KindAsteriskAsteriskToken:
		if a.isConstantTen(node.AsBinaryExpression().Left) {
			exponent = node.AsBinaryExpression().Right
		}
	case node.Kind == ast.KindCallExpression:
		call := node.AsCallExpression()
		if call.Arguments != nil && len(call.Arguments.Nodes) == 2 && a.tp.IsNodeReferenceToGlobalMember(call.Expression, "Math", "pow") &&
			call.Arguments.Nodes[1].Kind != ast.KindSpreadElement && a.isConstantTen(call.Arguments.Nodes[0]) {
			exponent = call.Arguments.Nodes[1]
		}
	}
	if exponent != nil {
		if value, ok := a.tp.EvaluateConstantNumber(exponent, exponent); ok {
			if value >= 1 && value <= 22 && value == math.Trunc(value) {
				return PreferEffectNumberConstantPrecision{Digits: int(value)}, true
			}
			return nil, false
		}
		return PreferEffectNumberExponentPrecision{Exponent: ast.SkipParentheses(exponent)}, true
	}
	value, ok := a.tp.EvaluateConstantNumber(node, node)
	if !ok {
		return nil, false
	}
	power := 10.0
	for n := 1; n <= 22; n++ {
		if value == power {
			return PreferEffectNumberConstantPrecision{Digits: n}, true
		}
		power *= 10
	}
	return nil, false
}

func (a *preferEffectNumberAnalyzer) isConstantTen(node *ast.Node) bool {
	value, ok := a.tp.EvaluateConstantNumber(node, node)
	return ok && value == 10
}

func (a *preferEffectNumberAnalyzer) samePrecision(left, right PreferEffectNumberPrecision) bool {
	leftExponent, leftIsExponent := left.(PreferEffectNumberExponentPrecision)
	rightExponent, rightIsExponent := right.(PreferEffectNumberExponentPrecision)
	if leftIsExponent && rightIsExponent {
		return a.sameExpression(leftExponent.Exponent, rightExponent.Exponent)
	}
	return left == right
}

type rangeComparison struct {
	low, high *ast.Node
}

func normalizedComparison(node *ast.Node, inclusive bool) (rangeComparison, bool) {
	node = ast.SkipParentheses(node)
	if node == nil || node.Kind != ast.KindBinaryExpression {
		return rangeComparison{}, false
	}
	binary := node.AsBinaryExpression()
	lessThan, greaterThan := ast.KindLessThanToken, ast.KindGreaterThanToken
	if inclusive {
		lessThan, greaterThan = ast.KindLessThanEqualsToken, ast.KindGreaterThanEqualsToken
	}
	switch binary.OperatorToken.Kind {
	case lessThan:
		return rangeComparison{binary.Left, binary.Right}, true
	case greaterThan:
		return rangeComparison{binary.Right, binary.Left}, true
	}
	return rangeComparison{}, false
}

func (a *preferEffectNumberAnalyzer) matchBetween(node *ast.Node) {
	binary := node.AsBinaryExpression()
	negated := false
	switch binary.OperatorToken.Kind {
	case ast.KindAmpersandAmpersandToken:
	case ast.KindBarBarToken:
		negated = true
	default:
		return
	}
	first, ok := normalizedComparison(binary.Left, !negated)
	if !ok {
		return
	}
	second, ok := normalizedComparison(binary.Right, !negated)
	if !ok {
		return
	}
	var value, minimum, maximum *ast.Node
	if negated {
		switch {
		case a.sameExpression(first.low, second.high):
			value, minimum, maximum = first.low, first.high, second.low
		case a.sameExpression(second.low, first.high):
			value, minimum, maximum = second.low, second.high, first.low
		default:
			return
		}
	} else {
		switch {
		case a.sameExpression(first.high, second.low):
			value, minimum, maximum = first.high, first.low, second.high
		case a.sameExpression(second.high, first.low):
			value, minimum, maximum = second.high, second.low, first.high
		default:
			return
		}
	}
	untyped, ok := a.numericOperands(value, minimum, maximum)
	if !ok {
		return
	}
	a.add(PreferEffectNumberMatch{
		Shape:   PreferEffectNumberBetween,
		Node:    node,
		Untyped: untyped,
		Between: &PreferEffectNumberBetweenOperands{Value: value, Minimum: minimum, Maximum: maximum, Negated: negated},
	})
}

func (a *preferEffectNumberAnalyzer) matchDivide(node *ast.Node) {
	conditional := node.AsConditionalExpression()
	condition := ast.SkipParentheses(conditional.Condition)
	if condition == nil || condition.Kind != ast.KindBinaryExpression {
		return
	}
	check := condition.AsBinaryExpression()
	var division, fallback *ast.Node
	switch check.OperatorToken.Kind {
	case ast.KindEqualsEqualsEqualsToken:
		division, fallback = conditional.WhenFalse, conditional.WhenTrue
	case ast.KindExclamationEqualsEqualsToken:
		division, fallback = conditional.WhenTrue, conditional.WhenFalse
	default:
		return
	}
	var divisor *ast.Node
	switch {
	case isUnsignedNumericLiteral(check.Right, 0):
		divisor = check.Left
	case isUnsignedNumericLiteral(check.Left, 0):
		divisor = check.Right
	default:
		return
	}
	division = ast.SkipParentheses(division)
	if division == nil || division.Kind != ast.KindBinaryExpression || division.AsBinaryExpression().OperatorToken.Kind != ast.KindSlashToken ||
		!a.sameExpression(division.AsBinaryExpression().Right, divisor) {
		return
	}
	dividend := division.AsBinaryExpression().Left
	untyped, ok := a.numericOperands(dividend, divisor)
	if !ok {
		return
	}
	a.add(PreferEffectNumberMatch{
		Shape:   PreferEffectNumberDivide,
		Node:    node,
		Untyped: untyped,
		Divide:  &PreferEffectNumberDivideOperands{Dividend: dividend, Divisor: divisor, Fallback: fallback},
	})
}

func (a *preferEffectNumberAnalyzer) numericOperand(node *ast.Node) (ok bool, untyped bool) {
	if node == nil {
		return false, false
	}
	if ast.IsInJSFile(node) {
		return true, true
	}
	return a.numericType(a.tp.GetTypeAtLocation(node), node)
}

func (a *preferEffectNumberAnalyzer) numericType(t *checker.Type, location *ast.Node) (ok bool, untyped bool) {
	if location != nil && ast.IsInJSFile(location) {
		return true, true
	}
	if t == nil {
		return false, false
	}
	if t.Flags()&checker.TypeFlagsAny != 0 {
		return true, true
	}
	return isNumberLikeType(t), false
}

func (a *preferEffectNumberAnalyzer) numericOperands(operands ...*ast.Node) (untyped bool, ok bool) {
	for _, operand := range operands {
		operandOk, operandUntyped := a.numericOperand(operand)
		if !operandOk {
			return false, false
		}
		untyped = untyped || operandUntyped
	}
	return untyped, true
}

func isNumberLikeType(t *checker.Type) bool {
	if t.Flags()&checker.TypeFlagsNumberLike != 0 {
		return true
	}
	if t.Flags()&checker.TypeFlagsUnion != 0 {
		for _, member := range t.Types() {
			if member.Flags()&checker.TypeFlagsNumberLike == 0 {
				return false
			}
		}
		return len(t.Types()) > 0
	}
	return false
}

func isPlainCallbackParameter(parameter *ast.Node) bool {
	return typeparser.IsPlainIdentifierParameter(parameter) && !ast.IsThisParameter(parameter) &&
		parameter.AsParameterDeclaration().QuestionToken == nil
}

func (a *preferEffectNumberAnalyzer) refersToParameter(node *ast.Node, parameter *ast.Node) bool {
	if node == nil || node.Kind != ast.KindIdentifier {
		return false
	}
	symbol := a.tp.GetSymbolAtLocation(node)
	return symbol != nil && symbol == parameter.Symbol()
}

func (a *preferEffectNumberAnalyzer) sameExpression(left, right *ast.Node) bool {
	left, right = ast.SkipParentheses(left), ast.SkipParentheses(right)
	if left == nil || right == nil || left.Kind != right.Kind {
		return false
	}
	switch left.Kind {
	case ast.KindIdentifier:
		leftSymbol, rightSymbol := a.tp.GetSymbolAtLocation(left), a.tp.GetSymbolAtLocation(right)
		return leftSymbol != nil && leftSymbol == rightSymbol
	case ast.KindThisKeyword:
		return true
	case ast.KindNumericLiteral:
		leftValue, leftOk := numericLiteralValue(left)
		rightValue, rightOk := numericLiteralValue(right)
		return leftOk && rightOk && leftValue == rightValue
	case ast.KindPropertyAccessExpression:
		leftAccess, rightAccess := left.AsPropertyAccessExpression(), right.AsPropertyAccessExpression()
		return (leftAccess.QuestionDotToken == nil) == (rightAccess.QuestionDotToken == nil) &&
			leftAccess.Name().Text() == rightAccess.Name().Text() && a.sameExpression(leftAccess.Expression, rightAccess.Expression)
	case ast.KindElementAccessExpression:
		leftAccess, rightAccess := left.AsElementAccessExpression(), right.AsElementAccessExpression()
		return (leftAccess.QuestionDotToken == nil) == (rightAccess.QuestionDotToken == nil) &&
			a.sameExpression(leftAccess.Expression, rightAccess.Expression) && a.sameExpression(leftAccess.ArgumentExpression, rightAccess.ArgumentExpression)
	case ast.KindCallExpression:
		leftCall, rightCall := left.AsCallExpression(), right.AsCallExpression()
		if (leftCall.QuestionDotToken == nil) != (rightCall.QuestionDotToken == nil) || leftCall.TypeArguments != nil || rightCall.TypeArguments != nil ||
			leftCall.Arguments == nil || rightCall.Arguments == nil || len(leftCall.Arguments.Nodes) != len(rightCall.Arguments.Nodes) ||
			!a.sameExpression(leftCall.Expression, rightCall.Expression) {
			return false
		}
		for i := range leftCall.Arguments.Nodes {
			if !a.sameExpression(leftCall.Arguments.Nodes[i], rightCall.Arguments.Nodes[i]) {
				return false
			}
		}
		return true
	case ast.KindBinaryExpression:
		leftBinary, rightBinary := left.AsBinaryExpression(), right.AsBinaryExpression()
		return leftBinary.OperatorToken.Kind == rightBinary.OperatorToken.Kind &&
			a.sameExpression(leftBinary.Left, rightBinary.Left) && a.sameExpression(leftBinary.Right, rightBinary.Right)
	case ast.KindPrefixUnaryExpression:
		leftPrefix, rightPrefix := left.AsPrefixUnaryExpression(), right.AsPrefixUnaryExpression()
		return leftPrefix.Operator == rightPrefix.Operator && a.sameExpression(leftPrefix.Operand, rightPrefix.Operand)
	}
	return false
}

func numericLiteralValue(node *ast.Node) (float64, bool) {
	node = ast.SkipParentheses(node)
	if node == nil {
		return 0, false
	}
	sign := 1.0
	if node.Kind == ast.KindPrefixUnaryExpression && node.AsPrefixUnaryExpression().Operator == ast.KindMinusToken {
		sign = -1
		node = ast.SkipParentheses(node.AsPrefixUnaryExpression().Operand)
	}
	if node == nil || node.Kind != ast.KindNumericLiteral {
		return 0, false
	}
	value, ok := parseNumericLiteral(node.Text())
	return sign * value, ok
}

func parseNumericLiteral(text string) (float64, bool) {
	value := float64(jsnum.FromString(text))
	return value, !math.IsNaN(value)
}

func IsSignedNumericLiteral(node *ast.Node) bool {
	_, ok := numericLiteralValue(node)
	return ok
}

func isUnsignedNumericLiteral(node *ast.Node, want float64) bool {
	node = ast.SkipParentheses(node)
	if node == nil || node.Kind != ast.KindNumericLiteral {
		return false
	}
	value, ok := parseNumericLiteral(node.Text())
	return ok && value == want
}

func preferEffectNumberMessageArgs(tp *typeparser.TypeParser, match PreferEffectNumberMatch) (string, string, string) {
	switch match.Shape {
	case PreferEffectNumberClamp:
		return "effect/Number.clamp", "nested min and max calls",
			"It takes the value and a { minimum, maximum } range; a NaN value is clamped to the minimum, while nested Math.min and Math.max return NaN."
	case PreferEffectNumberRound:
		return "effect/Number.round", "Math.round(x * 10 ** n) / 10 ** n", "It scales by 10 ** precision the same way."
	case PreferEffectNumberSumAll:
		return "effect/Number.sumAll", "a reduce that adds from 0", "Same result for numbers."
	case PreferEffectNumberMultiplyAll:
		return "effect/Number.multiplyAll", "a reduce that multiplies from 1", "It returns 0 at the first 0, so a later NaN is ignored."
	case PreferEffectNumberIncrement:
		return "effect/Number.increment", "a callback that adds 1", "Same result for numbers."
	case PreferEffectNumberDecrement:
		return "effect/Number.decrement", "a callback that subtracts 1", "Same result for numbers."
	case PreferEffectNumberOrder:
		flip := "Order.flip"
		if tp.SupportedEffectVersion() == typeparser.EffectMajorV3 {
			flip = "Order.reverse"
		}
		return "effect/Number.Order", "a subtraction comparator", "Wrap it in " + flip + " for descending order."
	case PreferEffectNumberBetween:
		return "effect/Number.between", "a range check", "A NaN minimum counts as satisfied, while a comparison with NaN is false."
	case PreferEffectNumberDivide:
		return "effect/Number.divide", "a zero check before a division", "It returns an Option, None for a 0 divisor; Option.getOrElse supplies the fallback."
	case PreferEffectNumberUnchangedStep:
		return "effect/Number.increment", "a callback returning n++", "n++ returns n before the increment, so the callback returns its input unchanged."
	case PreferEffectNumberExtremeMax:
		return "effect/Array.max with effect/Number.Order", "Math.max(...values)", "Spreading a large array can exceed the argument limit, and an empty array gives -Infinity."
	case PreferEffectNumberExtremeMin:
		return "effect/Array.min with effect/Number.Order", "Math.min(...values)", "Spreading a large array can exceed the argument limit, and an empty array gives Infinity."
	case PreferEffectNumberParse:
		return "effect/Number.parse", "a Number() or parseFloat conversion checked with isNaN", "It returns an Option, with None replacing NaN."
	}
	return "", "", ""
}
