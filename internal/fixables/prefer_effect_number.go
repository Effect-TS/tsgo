package fixables

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/effect-ts/tsgo/internal/fixable"
	"github.com/effect-ts/tsgo/internal/rewriter"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/ls"
)

const preferEffectNumberFixID = "preferEffectNumber_fix"

var PreferEffectNumberFix = fixable.Fixable{
	Name:        "preferEffectNumber",
	Description: "Replace hand-written numeric code with its effect/Number equivalent",
	ErrorCodes: []int32{
		tsdiag.Consider_0_instead_of_1_2_effect_preferEffectNumber.Code(),
	},
	FixIDs: []string{preferEffectNumberFixID},
	Run:    runPreferEffectNumberFix,
}

func runPreferEffectNumberFix(ctx *fixable.Context) []ls.CodeAction {
	selected := matchReportedAt(rules.AnalyzePreferEffectNumber(ctx.TypeParser, ctx.Checker, ctx.SourceFile), ctx.Span)
	if selected == nil {
		return nil
	}
	if action := preferEffectNumberAction(ctx, *selected); action != nil {
		return []ls.CodeAction{*action}
	}
	return nil
}

func matchReportedAt(matches []rules.PreferEffectNumberMatch, span core.TextRange) *rules.PreferEffectNumberMatch {
	var smallestOverlapping *rules.PreferEffectNumberMatch
	for _, match := range matches {
		if !match.Location.Intersects(span) && !span.ContainedBy(match.Location) {
			continue
		}
		if match.Location == span {
			return &match
		}
		if smallestOverlapping == nil || match.Location.Len() < smallestOverlapping.Location.Len() {
			smallestOverlapping = &match
		}
	}
	return smallestOverlapping
}

type preferEffectNumberTier uint8

const (
	preferEffectNumberNoAction preferEffectNumberTier = iota
	preferEffectNumberFixTier
	preferEffectNumberSuggestionTier
)

func classifyPreferEffectNumberAction(ctx *fixable.Context, match rules.PreferEffectNumberMatch, clamp *clampCall) (tier preferEffectNumberTier, behaviorChange string) {
	if !canRewritePreferEffectNumber(ctx, match, clamp) {
		return preferEffectNumberNoAction, ""
	}
	if reason := preferEffectNumberBehaviorChange(match, clamp); reason != "" {
		return preferEffectNumberSuggestionTier, reason
	}
	return preferEffectNumberFixTier, ""
}

func canRewritePreferEffectNumber(ctx *fixable.Context, match rules.PreferEffectNumberMatch, clamp *clampCall) bool {
	switch match.Shape {
	case rules.PreferEffectNumberUnchangedStep, rules.PreferEffectNumberExtremeMin, rules.PreferEffectNumberExtremeMax, rules.PreferEffectNumberParse:
		return false
	}
	if editWouldDropComments(ctx, match) {
		return false
	}
	switch match.Shape {
	case rules.PreferEffectNumberClamp:
		return clamp != nil
	case rules.PreferEffectNumberRound:
		round := match.Round
		exponent, ok := round.Precision.(rules.PreferEffectNumberExponentPrecision)
		return !ok || typeparser.IsSideEffectFreeExpression(exponent.Exponent) &&
			(!round.ValueIsRightFactor || typeparser.IsSideEffectFreeExpression(round.Value))
	case rules.PreferEffectNumberBetween:
		between := match.Between
		return allSideEffectFree(between.Value, between.Minimum, between.Maximum)
	case rules.PreferEffectNumberDivide:
		divide := match.Divide
		return allSideEffectFree(divide.Dividend, divide.Divisor) && !cannotMoveIntoThunk(divide.Fallback)
	}
	return true
}

func preferEffectNumberBehaviorChange(match rules.PreferEffectNumberMatch, clamp *clampCall) string {
	if ast.IsInJSFile(match.Node) || match.Untyped {
		return "the operands may not be numbers"
	}
	switch match.Shape {
	case rules.PreferEffectNumberMultiplyAll:
		return "Num.multiplyAll returns 0 at the first 0, ignoring a later NaN"
	case rules.PreferEffectNumberBetween:
		if match.Between.Negated {
			return "a NaN value is outside every range for Num.between, while the native check is false"
		}
		if !rules.IsSignedNumericLiteral(match.Between.Minimum) {
			return "Num.between treats a NaN minimum as satisfied"
		}
	case rules.PreferEffectNumberClamp:
		if clamp.reordersEffects() {
			return "the operands are evaluated in another order"
		}
	}
	return ""
}

func editWouldDropComments(ctx *fixable.Context, match rules.PreferEffectNumberMatch) bool {
	return rewriter.HasCommentsWithin(ctx.SourceFile, match.Node) ||
		match.Flow != nil && rewriter.HasCommentsWithin(ctx.SourceFile, rewriter.PipingFlowTransformationNode(match.Flow.Transformations().At(match.Index)))
}

func allSideEffectFree(nodes ...*ast.Node) bool {
	return !slices.ContainsFunc(nodes, func(node *ast.Node) bool { return !typeparser.IsSideEffectFreeExpression(node) })
}

func cannotMoveIntoThunk(node *ast.Node) bool {
	found := false
	var visit ast.Visitor
	visit = func(child *ast.Node) bool {
		if found || ast.IsFunctionLike(child) || ast.IsClassLike(child) {
			return false
		}
		if child.Kind == ast.KindAwaitExpression || child.Kind == ast.KindYieldExpression {
			found = true
			return true
		}
		//ets:ast-walk finds await and yield expressions in a fallback, which are not piping-flow steps
		child.ForEachChild(visit)
		return found
	}
	visit(node)
	return found
}

type clampCall struct {
	subject, minimum, maximum *ast.Node
	evaluationOrder           []*ast.Node
}

func newClampCall(operands *rules.PreferEffectNumberClampOperands) *clampCall {
	first, second := operands.Inner[0], operands.Inner[1]
	firstBound, secondBound := isClampBound(first), isClampBound(second)
	if firstBound == secondBound {
		return nil
	}
	subject, innerBound := first, second
	if firstBound {
		subject, innerBound = second, first
	}
	outerBound := operands.OuterBound
	clamp := &clampCall{subject: subject, minimum: outerBound, maximum: innerBound}
	if operands.InnerIsMax {
		clamp.minimum, clamp.maximum = innerBound, outerBound
	}
	if outerBound.Pos() < first.Pos() {
		clamp.evaluationOrder = []*ast.Node{outerBound, first, second}
	} else {
		clamp.evaluationOrder = []*ast.Node{first, second, outerBound}
	}
	return clamp
}

func (c *clampCall) reordersEffects() bool {
	target := []*ast.Node{c.subject, c.minimum, c.maximum}
	var source []*ast.Node
	for _, operand := range c.evaluationOrder {
		if !rules.IsSignedNumericLiteral(operand) {
			source = append(source, operand)
		}
	}
	for i, left := range source {
		for _, right := range source[i+1:] {
			if allSideEffectFree(left, right) {
				continue
			}
			if slices.Index(target, left) > slices.Index(target, right) {
				return true
			}
		}
	}
	return false
}

var clampBoundWords = map[string]bool{
	"lo": true, "hi": true, "low": true, "high": true, "lower": true, "upper": true,
	"min": true, "max": true, "minimum": true, "maximum": true, "limit": true, "bound": true,
}

func isClampBound(node *ast.Node) bool {
	if rules.IsSignedNumericLiteral(node) {
		return true
	}
	node = ast.SkipParentheses(node)
	if node == nil || node.Kind != ast.KindIdentifier {
		return false
	}
	return slices.ContainsFunc(camelCaseWords(node.Text()), func(word string) bool { return clampBoundWords[word] })
}

func camelCaseWords(name string) []string {
	var words []string
	var current []rune
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = current[:0]
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case r == '_' || r == '$' || unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r):
			if len(current) > 0 && (!unicode.IsUpper(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
				flush()
			}
			current = append(current, r)
		default:
			current = append(current, r)
		}
	}
	flush()
	return words
}

type preferEffectNumberModule struct {
	export    string
	alias     string
	specifier string
	isModule  func(tp *typeparser.TypeParser, node *ast.Node) bool
	isMember  func(tp *typeparser.TypeParser, node *ast.Node, name string) bool
}

var (
	numberModule = preferEffectNumberModule{
		export: "Number", alias: "Num", specifier: "effect/Number",
		isModule: (*typeparser.TypeParser).IsExpressionEffectNumberModule,
		isMember: (*typeparser.TypeParser).IsNodeReferenceToEffectNumberModuleApi,
	}
	optionModule = preferEffectNumberModule{
		export: "Option", alias: "Opt", specifier: "effect/Option",
		isModule: (*typeparser.TypeParser).IsExpressionEffectOptionModule,
		isMember: (*typeparser.TypeParser).IsNodeReferenceToEffectOptionModuleApi,
	}
	orderModule = preferEffectNumberModule{
		export: "Order", alias: "Order", specifier: "effect/Order",
		isModule: (*typeparser.TypeParser).IsExpressionEffectOrderModule,
		isMember: (*typeparser.TypeParser).IsNodeReferenceToEffectOrderModuleApi,
	}
)

type preferEffectNumberReferences struct {
	ctx      *fixable.Context
	location *ast.Node
	refs     map[string]*moduleMemberReference
	imports  []rewriter.NamespaceImport
	failed   bool
}

func (n *preferEffectNumberReferences) resolveOrImport(module preferEffectNumberModule, name string) {
	key := module.alias + "." + name
	if _, ok := n.refs[key]; ok {
		return
	}
	tp := n.ctx.TypeParser
	member := moduleMember{
		name:     name,
		isModule: func(node *ast.Node) bool { return module.isModule(tp, node) },
		isMember: func(node *ast.Node) bool { return module.isMember(tp, node, name) },
	}
	if reference := resolveModuleMember(n.ctx, n.location, typeparser.FindModuleReference(n.ctx.SourceFile, module.export), member); reference != nil {
		n.refs[key] = reference
		return
	}
	n.refs[key] = &moduleMemberReference{path: typeparser.ModuleReference{module.alias}, viaModule: true}
	if slices.ContainsFunc(n.imports, func(i rewriter.NamespaceImport) bool { return i.Alias == module.alias }) {
		return
	}
	if n.ctx.Checker.ResolveName(module.alias, n.location, ast.SymbolFlagsValue|ast.SymbolFlagsAlias, false) != nil {
		n.failed = true
		return
	}
	n.imports = append(n.imports, rewriter.NamespaceImport{Alias: module.alias, Specifier: module.specifier})
}

func (n *preferEffectNumberReferences) expression(tracker *rewriter.Tracker, module preferEffectNumberModule, name string) *ast.Node {
	return n.refs[module.alias+"."+name].expression(tracker, moduleMember{name: name})
}

var preferEffectNumberAPIs = map[rules.PreferEffectNumberShape]string{
	rules.PreferEffectNumberClamp:       "clamp",
	rules.PreferEffectNumberRound:       "round",
	rules.PreferEffectNumberSumAll:      "sumAll",
	rules.PreferEffectNumberMultiplyAll: "multiplyAll",
	rules.PreferEffectNumberIncrement:   "increment",
	rules.PreferEffectNumberDecrement:   "decrement",
	rules.PreferEffectNumberOrder:       "Order",
	rules.PreferEffectNumberBetween:     "between",
	rules.PreferEffectNumberDivide:      "divide",
}

type preferEffectNumberEdit struct {
	ctx     *fixable.Context
	tracker *rewriter.Tracker
	match   rules.PreferEffectNumberMatch
	clamp   *clampCall
	refs    *preferEffectNumberReferences
	api     string
	flip    string
}

func preferEffectNumberAction(ctx *fixable.Context, match rules.PreferEffectNumberMatch) *ls.CodeAction {
	var clamp *clampCall
	if match.Clamp != nil {
		clamp = newClampCall(match.Clamp)
	}
	tier, behaviorChange := classifyPreferEffectNumberAction(ctx, match, clamp)
	if tier == preferEffectNumberNoAction {
		return nil
	}
	api, ok := preferEffectNumberAPIs[match.Shape]
	if !ok {
		return nil
	}
	refs := &preferEffectNumberReferences{ctx: ctx, location: match.Node, refs: map[string]*moduleMemberReference{}}
	flip := "flip"
	if ctx.TypeParser.SupportedEffectVersion() == typeparser.EffectMajorV3 {
		flip = "reverse"
	}
	refs.resolveOrImport(numberModule, api)
	switch {
	case match.Shape == rules.PreferEffectNumberOrder && match.Callback.Descending:
		refs.resolveOrImport(orderModule, flip)
	case match.Shape == rules.PreferEffectNumberDivide:
		refs.resolveOrImport(optionModule, "getOrElse")
	}
	if refs.failed {
		return nil
	}

	description := "Replace with Num." + api
	if tier == preferEffectNumberSuggestionTier {
		description += " (may change behavior: " + behaviorChange + ")"
	}
	edited := true
	action := ctx.NewFixAction(fixable.FixAction{
		Description: description,
		Run: func(tracker *rewriter.Tracker) {
			edit := &preferEffectNumberEdit{ctx: ctx, tracker: tracker, match: match, clamp: clamp, refs: refs, api: api, flip: flip}
			if match.Flow != nil {
				edited = edit.rewriteFlow()
			} else {
				tracker.ReplaceNode(ctx.SourceFile, match.Node, edit.replacementForWalkedMatch(), nil)
			}
			if edited {
				tracker.InsertNamespaceImports(ctx.SourceFile, refs.imports)
			}
		},
	})
	if action == nil || !edited {
		return nil
	}
	if tier == preferEffectNumberFixTier {
		action.FixID = preferEffectNumberFixID
	}
	return action
}

func (e *preferEffectNumberEdit) call(callee *ast.Node, arguments ...*ast.Node) *ast.Node {
	return e.tracker.NewCallExpression(callee, nil, nil, e.tracker.NewNodeList(arguments), ast.NodeFlagsNone)
}

func (e *preferEffectNumberEdit) num(name string) *ast.Node {
	return e.refs.expression(e.tracker, numberModule, name)
}

func (e *preferEffectNumberEdit) clone(node *ast.Node) *ast.Node {
	return e.tracker.DeepCloneNode(ast.SkipParentheses(node))
}

func (e *preferEffectNumberEdit) rangeOptions(minimum, maximum *ast.Node) *ast.Node {
	return e.tracker.NewObjectLiteralExpression(e.tracker.NewNodeList([]*ast.Node{
		e.tracker.NewPropertyAssignment(nil, e.tracker.NewIdentifier("minimum"), nil, nil, minimum),
		e.tracker.NewPropertyAssignment(nil, e.tracker.NewIdentifier("maximum"), nil, nil, maximum),
	}), false)
}

func (e *preferEffectNumberEdit) clampReplacement() *ast.Node {
	cloneOperand := func(node *ast.Node) *ast.Node {
		if e.match.Clamp.OuterBoundIsPipedInput && node == e.match.Clamp.OuterBound {
			return e.tracker.PipingFlowPrefixExpression(e.match.Flow, e.match.Index)
		}
		return e.clone(node)
	}
	return e.call(e.num("clamp"), cloneOperand(e.clamp.subject), e.rangeOptions(cloneOperand(e.clamp.minimum), cloneOperand(e.clamp.maximum)))
}

func (e *preferEffectNumberEdit) rewriteFlow() bool {
	match := e.match
	switch match.Shape {
	case rules.PreferEffectNumberClamp:
		return e.tracker.ReplacePipingFlowPrefix(e.ctx.SourceFile, match.Flow, match.Index+1, e.clampReplacement())
	case rules.PreferEffectNumberSumAll, rules.PreferEffectNumberMultiplyAll:
		step := match.Flow.Transformations().At(match.Index)
		return e.tracker.ReplacePipingFlowTransformation(e.ctx.SourceFile, &step, rewriter.PipingFlowTransformationReplacement{Callee: e.num(e.api)})
	case rules.PreferEffectNumberIncrement, rules.PreferEffectNumberDecrement, rules.PreferEffectNumberOrder:
		replacement := e.num(e.api)
		if match.Callback.Descending {
			replacement = e.call(e.refs.expression(e.tracker, orderModule, e.flip), replacement)
		}
		return e.replaceCallback(replacement)
	}
	return true
}

func (e *preferEffectNumberEdit) replacementForWalkedMatch() *ast.Node {
	match := e.match
	switch match.Shape {
	case rules.PreferEffectNumberClamp:
		return e.clampReplacement()
	case rules.PreferEffectNumberRound:
		var precision *ast.Node
		switch p := match.Round.Precision.(type) {
		case rules.PreferEffectNumberConstantPrecision:
			precision = e.tracker.NewNumericLiteral(strconv.Itoa(p.Digits), ast.TokenFlagsNone)
		case rules.PreferEffectNumberExponentPrecision:
			precision = e.tracker.DeepCloneNode(p.Exponent)
		}
		return e.call(e.num("round"), e.clone(match.Round.Value), precision)
	case rules.PreferEffectNumberSumAll, rules.PreferEffectNumberMultiplyAll:
		return e.call(e.num(e.api), e.tracker.DeepCloneNode(match.ReducedArray))
	case rules.PreferEffectNumberBetween:
		between := match.Between
		replacement := e.call(e.num("between"), e.clone(between.Value), e.rangeOptions(e.clone(between.Minimum), e.clone(between.Maximum)))
		if between.Negated {
			replacement = e.tracker.NewPrefixUnaryExpression(ast.KindExclamationToken, replacement)
		}
		return replacement
	case rules.PreferEffectNumberDivide:
		divide := match.Divide
		fallback := e.clone(divide.Fallback)
		if ast.SkipParentheses(divide.Fallback).Kind == ast.KindObjectLiteralExpression {
			fallback = e.tracker.NewParenthesizedExpression(fallback)
		}
		thunk := e.tracker.NewArrowFunction(nil, nil, e.tracker.NewNodeList(nil), nil, nil, e.tracker.NewToken(ast.KindEqualsGreaterThanToken), fallback)
		quotient := e.call(e.num("divide"), e.clone(divide.Dividend), e.clone(divide.Divisor))
		return e.call(e.refs.expression(e.tracker, optionModule, "getOrElse"), quotient, thunk)
	}
	return nil
}

func (e *preferEffectNumberEdit) replaceCallback(replacement *ast.Node) bool {
	tracker, match := e.tracker, e.match
	step := match.Flow.Transformations().At(match.Index)
	var typeArguments *ast.NodeList
	if step.TypeArguments() != nil {
		typeArguments = tracker.NewNodeList(cloneAll(tracker, step.TypeArguments().Nodes))
	}
	original := rewriter.PipingFlowTransformationNode(step)
	if match.Callback.IsStepSubject {
		var questionDot *ast.Node
		flags := ast.NodeFlagsNone
		if original != nil && original.Kind == ast.KindCallExpression {
			questionDot = tracker.DeepCloneNode(original.AsCallExpression().QuestionDotToken)
			flags = original.Flags & ast.NodeFlagsOptionalChain
		}
		applied := tracker.NewCallExpression(tracker.DeepCloneNode(step.Callee()), questionDot, typeArguments, tracker.NewNodeList([]*ast.Node{replacement}), flags)
		return tracker.ReplacePipingFlowPrefix(e.ctx.SourceFile, match.Flow, 1, applied)
	}
	transformationEditDropsOptionalChain := original != nil && ast.IsOptionalChain(original)
	if transformationEditDropsOptionalChain {
		return false
	}
	arguments := cloneAll(tracker, step.Args().Copy())
	arguments[match.Callback.ArgIndex] = replacement
	return tracker.ReplacePipingFlowTransformation(e.ctx.SourceFile, &step, rewriter.PipingFlowTransformationReplacement{
		Callee:        tracker.DeepCloneNode(step.Callee()),
		TypeArguments: typeArguments,
		Arguments:     tracker.NewNodeList(arguments),
	})
}

func cloneAll[S ~[]*ast.Node](tracker *rewriter.Tracker, nodes S) []*ast.Node {
	clones := make([]*ast.Node, len(nodes))
	for i, node := range nodes {
		clones[i] = tracker.DeepCloneNode(node)
	}
	return clones
}
