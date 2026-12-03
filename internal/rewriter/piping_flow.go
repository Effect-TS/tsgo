package rewriter

import (
	"slices"
	"strings"

	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/astnav"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// PipingFlowTransformationReplacement describes a replacement operator in its
// normalized, pipeable form. A nil Arguments list represents a bare operator;
// a non-nil list represents a call, including an explicit zero-argument call.
type PipingFlowTransformationReplacement struct {
	Callee        *ast.Node
	TypeArguments *ast.NodeList
	Arguments     *ast.NodeList
}

// ReplacePipingFlowPrefix replaces the subject and the requested leading
// transformations with a complete replacement expression while retaining any
// transformations that follow the prefix. It edits nothing and returns false
// when the prefix ends in an Effect.fn step, whose subject is a function body
// rather than an expression.
func (t *Tracker) ReplacePipingFlowPrefix(
	sourceFile *ast.SourceFile,
	flow *typeparser.PipingFlow,
	transformationCount int,
	replacementSubject *ast.Node,
) bool {
	if t == nil || sourceFile == nil || flow == nil || replacementSubject == nil ||
		transformationCount <= 0 || transformationCount > flow.Transformations().Len() {
		return false
	}

	last := flow.Transformations().At(transformationCount - 1)
	transformationNode := pipingFlowTransformationNode(last)
	var target *ast.Node
	switch last.Kind() {
	case typeparser.TransformationKindCall,
		typeparser.TransformationKindDataFirst,
		typeparser.TransformationKindDataLast,
		typeparser.TransformationKindCallWithOptionals:
		target = transformationNode
	case typeparser.TransformationKindPipe:
		return t.replaceFunctionPipePrefix(sourceFile, transformationNode, replacementSubject)
	case typeparser.TransformationKindPipeable:
		return t.replaceMethodPipePrefix(sourceFile, transformationNode, replacementSubject)
	default:
		return false
	}
	if target == nil {
		return false
	}

	ast.SetParentInChildren(replacementSubject)
	t.ReplaceNode(sourceFile, target, replacementSubject, nil)
	return true
}

func (t *Tracker) replaceFunctionPipePrefix(sourceFile *ast.SourceFile, lastTransformation *ast.Node, replacementSubject *ast.Node) bool {
	callNode, call, argumentIndex := containingCallArgument(lastTransformation)
	if call == nil || argumentIndex < 1 {
		return false
	}

	remainingArguments := cloneNodeListNodesFrom(t, call.Arguments, argumentIndex+1)
	replacement := replacementSubject
	if len(remainingArguments) > 0 {
		valueTypes := pipeValueTypesOf(call, typeparser.TransformationKindPipe)
		if valueTypes.layout == pipeTypeArgumentsNotPerValue {
			return false
		}
		typeArguments := valueTypes.cloneFrom(t, valueTypes.producedBy(argumentIndex))
		arguments := append([]*ast.Node{replacementSubject}, remainingArguments...)
		replacement = t.NewCallExpression(
			t.DeepCloneNode(call.Expression),
			t.DeepCloneNode(call.QuestionDotToken),
			typeArguments,
			t.NewNodeList(arguments),
			callNode.Flags,
		)
	}
	ast.SetParentInChildren(replacement)
	t.ReplaceNode(sourceFile, callNode, replacement, nil)
	return true
}

func (t *Tracker) replaceMethodPipePrefix(sourceFile *ast.SourceFile, lastTransformation *ast.Node, replacementSubject *ast.Node) bool {
	callNode, call, argumentIndex := containingCallArgument(lastTransformation)
	if call == nil || argumentIndex < 0 {
		return false
	}
	access := call.Expression.AsPropertyAccessExpression()
	if access == nil || access.Name() == nil {
		return false
	}

	remainingArguments := cloneNodeListNodesFrom(t, call.Arguments, argumentIndex+1)
	replacement := replacementSubject
	if len(remainingArguments) > 0 {
		valueTypes := pipeValueTypesOf(call, typeparser.TransformationKindPipeable)
		if valueTypes.layout == pipeTypeArgumentsNotPerValue {
			return false
		}
		typeArguments := valueTypes.cloneFrom(t, valueTypes.producedBy(argumentIndex))
		replacementAccess := t.NewPropertyAccessExpression(
			replacementSubject,
			t.DeepCloneNode(access.QuestionDotToken),
			t.DeepCloneNode(access.Name()),
			call.Expression.Flags,
		)
		replacement = t.NewCallExpression(
			replacementAccess,
			t.DeepCloneNode(call.QuestionDotToken),
			typeArguments,
			t.NewNodeList(remainingArguments),
			callNode.Flags,
		)
	}
	ast.SetParentInChildren(replacement)
	t.ReplaceNode(sourceFile, callNode, replacement, nil)
	return true
}

// PipingFlowPrefixExpression returns a new expression, cloned from the source,
// that evaluates the flow's subject and its first count transformations. It
// covers the prefixes TransformationInputNode has no node for: a prefix that
// ends inside x.pipe(...) or pipe(x, ...) after the first step becomes the
// receiver or first argument with the earlier pipe arguments, and with the
// pipe call's type arguments for those positions. It returns nil when the
// prefix has no expression form: an Effect.fn step, an optional chain, or
// pipe type arguments that do not follow pipe's positional layout.
func (t *Tracker) PipingFlowPrefixExpression(flow *typeparser.PipingFlow, count int) *ast.Node {
	if t == nil || flow == nil || count < 0 || count > flow.Transformations().Len() {
		return nil
	}
	if count == flow.Transformations().Len() {
		return t.DeepCloneNode(flow.Node())
	}
	if input := flow.TransformationInputNode(count); input != nil {
		return t.DeepCloneNode(input)
	}
	next := flow.Transformations().At(count)
	if next.Kind() != typeparser.TransformationKindPipe && next.Kind() != typeparser.TransformationKindPipeable {
		return nil
	}
	_, call, argumentIndex := containingCallArgument(pipingFlowTransformationNode(next))
	if call == nil || call.QuestionDotToken != nil {
		return nil
	}
	if next.Kind() == typeparser.TransformationKindPipe {
		if argumentIndex < 1 {
			return nil
		}
		if argumentIndex == 1 {
			return t.DeepCloneNode(call.Arguments.Nodes[0])
		}
		valueTypes := pipeValueTypesOf(call, typeparser.TransformationKindPipe)
		if valueTypes.layout == pipeTypeArgumentsNotPerValue {
			return nil
		}
		return t.NewCallExpression(
			t.DeepCloneNode(call.Expression),
			nil,
			valueTypes.cloneThrough(t, valueTypes.producedBy(argumentIndex-1)),
			t.NewNodeList(cloneNodes(t, call.Arguments.Nodes[:argumentIndex])),
			ast.NodeFlagsNone,
		)
	}
	if argumentIndex < 0 || !ast.IsPropertyAccessExpression(call.Expression) {
		return nil
	}
	access := call.Expression.AsPropertyAccessExpression()
	if access.QuestionDotToken != nil {
		return nil
	}
	receiver := t.DeepCloneNode(access.Expression)
	if argumentIndex == 0 {
		return receiver
	}
	valueTypes := pipeValueTypesOf(call, typeparser.TransformationKindPipeable)
	if valueTypes.layout == pipeTypeArgumentsNotPerValue {
		return nil
	}
	return t.NewCallExpression(
		t.NewPropertyAccessExpression(receiver, nil, t.DeepCloneNode(access.Name()), ast.NodeFlagsNone),
		nil,
		valueTypes.cloneThrough(t, valueTypes.producedBy(argumentIndex-1)),
		t.NewNodeList(cloneNodes(t, call.Arguments.Nodes[:argumentIndex])),
		ast.NodeFlagsNone,
	)
}

type pipeTypeArgumentsLayout int

const (
	pipeWithoutTypeArguments pipeTypeArgumentsLayout = iota
	pipeTypeArgumentPerValue
	pipeTypeArgumentsNotPerValue
)

type pipeValueTypes struct {
	layout              pipeTypeArgumentsLayout
	values              []*ast.Node
	firstArgumentOutput int
}

func pipeValueTypesOf(call *ast.CallExpression, kind typeparser.TransformationKind) pipeValueTypes {
	firstArgumentOutput := 0
	if kind == typeparser.TransformationKindPipeable {
		firstArgumentOutput = 1
	}
	if call.TypeArguments == nil {
		return pipeValueTypes{layout: pipeWithoutTypeArguments, firstArgumentOutput: firstArgumentOutput}
	}
	if len(call.TypeArguments.Nodes) != firstArgumentOutput+len(call.Arguments.Nodes) {
		return pipeValueTypes{layout: pipeTypeArgumentsNotPerValue, firstArgumentOutput: firstArgumentOutput}
	}
	return pipeValueTypes{layout: pipeTypeArgumentPerValue, values: call.TypeArguments.Nodes, firstArgumentOutput: firstArgumentOutput}
}

func (types pipeValueTypes) producedBy(argumentIndex int) int {
	return types.firstArgumentOutput + argumentIndex
}

func (types pipeValueTypes) cloneFrom(t *Tracker, value int) *ast.NodeList {
	if types.layout != pipeTypeArgumentPerValue {
		return nil
	}
	return t.NewNodeList(cloneNodes(t, types.values[value:]))
}

func (types pipeValueTypes) cloneThrough(t *Tracker, value int) *ast.NodeList {
	if types.layout != pipeTypeArgumentPerValue {
		return nil
	}
	return t.NewNodeList(cloneNodes(t, types.values[:value+1]))
}

func containingCallArgument(node *ast.Node) (*ast.Node, *ast.CallExpression, int) {
	for child := node; child != nil && child.Parent != nil; child = child.Parent {
		parent := child.Parent
		if !ast.IsCallExpression(parent) {
			continue
		}
		call := parent.AsCallExpression()
		if call == nil || call.Arguments == nil {
			continue
		}
		for index, argument := range call.Arguments.Nodes {
			if argument == child {
				return parent, call, index
			}
		}
	}
	return nil, nil, -1
}

// PipingFlowTransformationNode returns the node that ReplacePipingFlowTransformation
// rewrites for transformation, and that ReplacePipingFlowPrefix rewrites when
// transformation ends a call-like prefix: the call that applies it, or the
// operator itself for a pipe argument. Edits reprint it, so a fix that must
// keep comments checks this node for them.
func PipingFlowTransformationNode(transformation typeparser.PipingFlowTransformation) *ast.Node {
	return pipingFlowTransformationNode(transformation)
}

func pipingFlowTransformationNode(transformation typeparser.PipingFlowTransformation) *ast.Node {
	if transformation.Callee() == nil {
		return nil
	}
	call := callExpressionForCallee(transformation.Callee())
	if transformation.Kind() == typeparser.TransformationKindCall {
		// Curried factories decompose into a factory call and a trailing
		// application; the replaced node is the outermost applied call.
		call = typeparser.AppliedCallExpression(call)
	}
	if call != nil {
		return call.AsNode()
	}
	return transformation.Callee()
}

func callExpressionForCallee(callee *ast.Node) *ast.CallExpression {
	if callee == nil || callee.Parent == nil || !ast.IsCallExpression(callee.Parent) {
		return nil
	}
	call := callee.Parent.AsCallExpression()
	if call == nil || call.Expression != callee {
		return nil
	}
	return call
}

// RemoveTrailingPipingFlowTransformation removes the last step while retaining
// its input and any earlier transformations. Unsupported flows produce no edits.
func (t *Tracker) RemoveTrailingPipingFlowTransformation(sf *ast.SourceFile, flow *typeparser.PipingFlow) bool {
	if t == nil || sf == nil || flow == nil || flow.Transformations().Len() == 0 {
		return false
	}
	last := flow.Transformations().Len() - 1
	terminal := flow.Transformations().At(last)
	if terminal.Callee() == nil || terminal.Callee().Flags&ast.NodeFlagsOptionalChain != 0 {
		return false
	}
	switch terminal.Kind() {
	case typeparser.TransformationKindDataFirst, typeparser.TransformationKindDataLast, typeparser.TransformationKindCall:
		call := callExpressionForCallee(terminal.Callee())
		if call == nil || call.AsNode().Flags&ast.NodeFlagsOptionalChain != 0 {
			return false
		}
		callNode := call.AsNode()
		if terminal.Kind() == typeparser.TransformationKindCall {
			for callNode != flow.Node() {
				applied := callNode
				for applied.Parent != nil && applied.Parent.Kind == ast.KindParenthesizedExpression {
					applied = applied.Parent
				}
				if applied.Parent == nil || !ast.IsCallExpression(applied.Parent) || applied.Parent.AsCallExpression().Expression != applied {
					break
				}
				callNode = applied.Parent
				if callNode.Flags&ast.NodeFlagsOptionalChain != 0 {
					return false
				}
			}
		}
		input := flow.TransformationInputNode(last)
		if terminal.Kind() == typeparser.TransformationKindCall {
			call = callNode.AsCallExpression()
			if call.Arguments == nil || len(call.Arguments.Nodes) != 1 {
				return false
			}
			input = call.Arguments.Nodes[0]
		}
		if input == nil {
			return false
		}
		t.ReplaceNode(sf, callNode, input, nil)
		return true

	case typeparser.TransformationKindPipe, typeparser.TransformationKindPipeable:
		node := pipingFlowTransformationNode(terminal)
		if node == nil || node.Flags&ast.NodeFlagsOptionalChain != 0 {
			return false
		}
		callNode, call, index := containingCallArgument(node)
		if call == nil || index < 0 || callNode.Flags&ast.NodeFlagsOptionalChain != 0 {
			return false
		}
		arguments := call.Arguments.Nodes
		minimum := 1
		if terminal.Kind() == typeparser.TransformationKindPipe {
			minimum = 2
		}
		if len(arguments) == minimum {
			var input *ast.Node
			if terminal.Kind() == typeparser.TransformationKindPipe {
				input = arguments[0]
			} else if ast.IsPropertyAccessExpression(call.Expression) {
				input = call.Expression.AsPropertyAccessExpression().Expression
			}
			if input == nil {
				return false
			}
			t.ReplaceNode(sf, callNode, input, nil)
			return true
		}
		var span core.TextRange
		switch {
		case index < len(arguments)-1:
			span = core.NewTextRange(scanner.GetTokenPosOfNode(arguments[index], sf, false), scanner.GetTokenPosOfNode(arguments[index+1], sf, false))
		case index > 0:
			span = core.NewTextRange(arguments[index-1].End(), arguments[index].End())
			start := scanner.GetTokenPosOfNode(arguments[index], sf, false)
			text := sf.Text()
			trivia := text[span.Pos():start]
			if strings.Contains(trivia, "//") || strings.Contains(trivia, "/*") {
				separator := scanner.SkipTrivia(text, span.Pos())
				if separator >= start || text[separator] != ',' {
					return false
				}
				trimStart := start
				for trimStart > span.Pos() && (trimStart-1 == separator || text[trimStart-1] == ' ' || text[trimStart-1] == '\t') {
					trimStart--
				}
				t.DeleteRange(sf, core.NewTextRange(trimStart, span.End()))
				if separator < trimStart {
					t.DeleteRange(sf, core.NewTextRange(separator, separator+1))
				}
				return true
			}
		default:
			return false
		}
		t.DeleteRange(sf, span)
		return true
	}
	return false
}

// ReplacePipingFlowTransformation replaces a transformation while preserving
// how its input is applied in source: as a pipe argument, a data-first or
// data-last argument, or a unary/curried application. A call with optional
// arguments keeps them after the input.
func (t *Tracker) ReplacePipingFlowTransformation(
	sourceFile *ast.SourceFile,
	transformation *typeparser.PipingFlowTransformation,
	replacement PipingFlowTransformationReplacement,
) bool {
	if t == nil || sourceFile == nil || transformation == nil || replacement.Callee == nil {
		return false
	}
	transformationNode := pipingFlowTransformationNode(*transformation)
	if transformationNode == nil {
		return false
	}

	switch transformation.Kind() {
	case typeparser.TransformationKindPipe,
		typeparser.TransformationKindPipeable,
		typeparser.TransformationKindEffectFn,
		typeparser.TransformationKindEffectFnUntraced:
		replacementNode := t.pipingFlowOperator(replacement)
		ast.SetParentInChildren(replacementNode)
		t.ReplaceNode(sourceFile, transformationNode, replacementNode, nil)
		return true

	case typeparser.TransformationKindDataFirst, typeparser.TransformationKindDataLast:
		call := transformationNode.AsCallExpression()
		if call == nil || call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
			return false
		}
		arguments := cloneNodeListNodes(t, replacement.Arguments)
		subjectIndex := 0
		if transformation.Kind() == typeparser.TransformationKindDataLast {
			subjectIndex = len(call.Arguments.Nodes) - 1
		}
		subject := t.DeepCloneNode(call.Arguments.Nodes[subjectIndex])
		if transformation.Kind() == typeparser.TransformationKindDataFirst {
			arguments = append([]*ast.Node{subject}, arguments...)
		} else {
			arguments = append(arguments, subject)
		}
		replacementNode := t.NewCallExpression(
			replacement.Callee,
			nil,
			replacement.TypeArguments,
			t.NewNodeList(arguments),
			ast.NodeFlagsNone,
		)
		ast.SetParentInChildren(replacementNode)
		t.ReplaceNode(sourceFile, transformationNode, replacementNode, nil)
		return true

	case typeparser.TransformationKindCall:
		call := transformationNode.AsCallExpression()
		if call == nil || call.Arguments == nil || len(call.Arguments.Nodes) != 1 {
			return false
		}
		operator := t.pipingFlowOperator(replacement)
		replacementNode := t.NewCallExpression(
			operator,
			nil,
			nil,
			t.NewNodeList([]*ast.Node{t.DeepCloneNode(call.Arguments.Nodes[0])}),
			ast.NodeFlagsNone,
		)
		ast.SetParentInChildren(replacementNode)
		t.ReplaceNode(sourceFile, transformationNode, replacementNode, nil)
		return true

	case typeparser.TransformationKindCallWithOptionals:
		call := transformationNode.AsCallExpression()
		if call == nil || call.Arguments == nil || len(call.Arguments.Nodes) < 2 {
			return false
		}
		replacementNode := t.NewCallExpression(
			t.pipingFlowOperator(replacement),
			nil,
			nil,
			cloneNodeList(t, call.Arguments),
			ast.NodeFlagsNone,
		)
		ast.SetParentInChildren(replacementNode)
		t.ReplaceNode(sourceFile, transformationNode, replacementNode, nil)
		return true
	}

	return false
}

func (t *Tracker) pipingFlowOperator(replacement PipingFlowTransformationReplacement) *ast.Node {
	if replacement.Arguments == nil && replacement.TypeArguments == nil {
		return replacement.Callee
	}
	return t.NewCallExpression(
		replacement.Callee,
		nil,
		replacement.TypeArguments,
		replacement.Arguments,
		ast.NodeFlagsNone,
	)
}

func cloneNodeListNodes(t *Tracker, list *ast.NodeList) []*ast.Node {
	if list == nil {
		return nil
	}
	return cloneNodes(t, list.Nodes)
}

func cloneNodes(t *Tracker, list []*ast.Node) []*ast.Node {
	nodes := make([]*ast.Node, len(list))
	for i, node := range list {
		nodes[i] = t.DeepCloneNode(node)
	}
	return nodes
}

func cloneNodeListNodesFrom(t *Tracker, list *ast.NodeList, start int) []*ast.Node {
	if list == nil || start >= len(list.Nodes) {
		return nil
	}
	nodes := make([]*ast.Node, len(list.Nodes)-start)
	for i, node := range list.Nodes[start:] {
		nodes[i] = t.DeepCloneNode(node)
	}
	return nodes
}

func cloneNodeList(t *Tracker, list *ast.NodeList) *ast.NodeList {
	if list == nil {
		return nil
	}
	return t.NewNodeList(cloneNodeListNodes(t, list))
}

// CollapsePipingFlowTransformations replaces an inclusive range of adjacent
// steps with one operator at the last step. Nested applications are rewritten
// together so removing an input step cannot overlap the replacement edit.
func (t *Tracker) CollapsePipingFlowTransformations(sourceFile *ast.SourceFile, flow *typeparser.PipingFlow, start, end int, replacement PipingFlowTransformationReplacement) bool {
	if t == nil || sourceFile == nil || flow == nil || start < 0 || end < start || end >= flow.Transformations().Len() || replacement.Callee == nil {
		return false
	}
	steps := make(map[*ast.Node]int)
	emptiedPipes := make(map[*ast.Node]typeparser.TransformationKind)
	for i := start; i <= end; i++ {
		node := pipingFlowTransformationNode(flow.Transformations().At(i))
		if node == nil {
			return false
		}
		steps[node] = i
		kind := flow.Transformations().At(i).Kind()
		if i < end && (kind == typeparser.TransformationKindPipe || kind == typeparser.TransformationKindPipeable) {
			call, _, _ := containingCallArgument(node)
			emptiedPipes[call] = kind
		}
	}
	// Find the smallest source subtree containing all edited steps. Pipe
	// arguments require their containing call so they can be removed as a list.
	target := pipingFlowTransformationNode(flow.Transformations().At(end))
	for i := start; i <= end; i++ {
		node := pipingFlowTransformationNode(flow.Transformations().At(i))
		if isPipingFlowArgument(flow.Transformations().At(i).Kind()) {
			call, _, _ := containingCallArgument(node)
			node = call
		}
		if node == nil {
			return false
		}
		for target != nil && !nodeWithin(node, target) {
			target = target.Parent
		}
	}
	if target == nil {
		return false
	}
	var replaced *ast.Node
	var visitor *ast.NodeVisitor
	visitor = ast.NewNodeVisitor(func(node *ast.Node) *ast.Node {
		index, matched := steps[node]
		if !matched {
			updated := visitor.VisitEachChild(node)
			if kind, changed := emptiedPipes[node]; changed {
				call := updated.AsCallExpression()
				if kind == typeparser.TransformationKindPipeable && (call.Arguments == nil || len(call.Arguments.Nodes) == 0) {
					return call.Expression.AsPropertyAccessExpression().Expression
				}
				if kind == typeparser.TransformationKindPipe && call.Arguments != nil && len(call.Arguments.Nodes) == 1 {
					return call.Arguments.Nodes[0]
				}
			}
			return updated
		}
		step := flow.Transformations().At(index)
		if isPipingFlowArgument(step.Kind()) {
			if index < end {
				return nil
			}
			replaced = t.pipingFlowOperator(replacement)
			return replaced
		}
		input := flow.TransformationInputNode(index)
		if input == nil {
			return node
		}
		subject := visitor.VisitNode(input)
		if index < end {
			return subject
		}
		arguments := cloneNodeListNodes(t, replacement.Arguments)
		switch step.Kind() {
		case typeparser.TransformationKindDataFirst:
			arguments = append([]*ast.Node{subject}, arguments...)
		case typeparser.TransformationKindDataLast:
			arguments = append(arguments, subject)
		default:
			replaced = t.NewCallExpression(t.pipingFlowOperator(replacement), nil, nil, t.NewNodeList([]*ast.Node{subject}), ast.NodeFlagsNone)
			return replaced
		}
		replaced = t.NewCallExpression(replacement.Callee, nil, replacement.TypeArguments, t.NewNodeList(arguments), ast.NodeFlagsNone)
		return replaced
	}, t.NodeFactory, ast.NodeVisitorHooks{})
	visited := visitor.VisitNode(target)
	result := t.DeepCloneNode(visited)
	removed := make([]*ast.Node, 0, end-start+1)
	for i := start; i <= end; i++ {
		removed = append(removed, pipingFlowTransformationNode(flow.Transformations().At(i)))
	}
	t.retainPipingFlowComments(sourceFile, target, visited, result, removed, flow.TransformationInputNode(start), replaced)
	ast.SetParentInChildren(result)
	t.ReplaceNode(sourceFile, target, result, nil)
	return true
}

// PipePipingFlowTransformations replaces target, the expression that
// evaluates the flow's subject and its first count steps, with the input of
// step start piped through the steps start to end-1, as in
// input.pipe(f, g(a)), and applied to the steps end to count-1 as calls.
// Comments in target stay with the subject, callee or argument they are
// written in or before; a comment elsewhere in a step trails that step's
// operator. It edits nothing and returns false when step start has no input
// node.
func (t *Tracker) PipePipingFlowTransformations(sourceFile *ast.SourceFile, target *ast.Node, flow *typeparser.PipingFlow, start, end, count int) bool {
	if t == nil || sourceFile == nil || target == nil || flow == nil || start < 0 || end < start || count < end || count > flow.Transformations().Len() {
		return false
	}
	input := flow.TransformationInputNode(start)
	if input == nil {
		return false
	}
	// Each kept source node is cloned on its own, so the clone of every
	// comment owner is known.
	clones := make(map[*ast.Node]*ast.Node)
	var kept []*ast.Node
	clone := func(node *ast.Node) *ast.Node {
		cloned := t.DeepCloneNode(node)
		kept = append(kept, node)
		pairPipingFlowClones(node, cloned, func(original, clone *ast.Node) {
			if original.Pos() >= 0 {
				clones[original] = clone
			}
		})
		return cloned
	}
	cloneArgs := func(step typeparser.PipingFlowTransformation) []*ast.Node {
		args := make([]*ast.Node, 0, step.Args().Len())
		for _, a := range step.Args().All() {
			args = append(args, clone(a))
		}
		return args
	}
	// The source node of each step, and the operator built for it.
	var stepNodes, operators []*ast.Node

	subject := clone(input)
	pipeArgs := make([]*ast.Node, 0, end-start)
	for i := start; i < end; i++ {
		step := flow.Transformations().At(i)
		arg := clone(step.Callee())
		if step.Args().Len() > 0 {
			arg = t.NewCallExpression(arg, nil, nil, t.NewNodeList(cloneArgs(step)), ast.NodeFlagsNone)
		}
		stepNodes = append(stepNodes, pipingFlowTransformationNode(step))
		operators = append(operators, arg)
		pipeArgs = append(pipeArgs, arg)
	}
	pipeAccess := t.NewPropertyAccessExpression(subject, nil, t.NewIdentifier("pipe"), ast.NodeFlagsNone)
	result := t.NewCallExpression(pipeAccess, nil, nil, t.NewNodeList(pipeArgs), ast.NodeFlagsNone)
	for i := end; i < count; i++ {
		step := flow.Transformations().At(i)
		if step.Kind() == typeparser.TransformationKindEffectFn || step.Kind() == typeparser.TransformationKindEffectFnUntraced {
			continue
		}
		callee := clone(step.Callee())
		switch {
		case step.Kind() == typeparser.TransformationKindCall:
			result = t.NewCallExpression(callee, nil, nil, t.NewNodeList([]*ast.Node{result}), ast.NodeFlagsNone)
		case step.Kind() == typeparser.TransformationKindCallWithOptionals:
			result = t.NewCallExpression(callee, nil, nil, t.NewNodeList(append([]*ast.Node{result}, cloneArgs(step)...)), ast.NodeFlagsNone)
		case step.Args().Len() > 0:
			// Curried form: callee(args...)(result)
			curried := t.NewCallExpression(callee, nil, nil, t.NewNodeList(cloneArgs(step)), ast.NodeFlagsNone)
			result = t.NewCallExpression(curried, nil, nil, t.NewNodeList([]*ast.Node{result}), ast.NodeFlagsNone)
		default:
			result = t.NewCallExpression(callee, nil, nil, t.NewNodeList([]*ast.Node{result}), ast.NodeFlagsNone)
		}
		stepNodes = append(stepNodes, pipingFlowTransformationNode(step))
		operators = append(operators, result)
	}

	t.retainPipedFlowComments(sourceFile, target, result, clones, kept, stepNodes, operators, len(pipeArgs))
	ast.SetParentInChildren(result)
	t.ReplaceNode(sourceFile, target, result, nil)
	return true
}

// retainPipedFlowComments re-attaches the comments of target to result, built
// by PipePipingFlowTransformations from the kept nodes, whose clones are in
// clones, and from the steps, whose source nodes are stepNodes and whose
// built operators are operators, the first piped of them piped.
func (t *Tracker) retainPipedFlowComments(sourceFile *ast.SourceFile, target, result *ast.Node, clones map[*ast.Node]*ast.Node, kept, stepNodes, operators []*ast.Node, piped int) {
	comments := sourceComments(sourceFile, scanner.GetTokenPosOfNode(target, sourceFile, false), target.End())
	text := sourceFile.Text()
	// innermost returns the index of the shortest of nodes whose range, from
	// its position to end(node), contains comment, or -1.
	innermost := func(comment ast.CommentRange, nodes []*ast.Node, end func(*ast.Node) int) int {
		found := -1
		for i, node := range nodes {
			if node != nil && node.Pos() >= 0 && comment.Pos() >= node.Pos() && comment.End() <= end(node) &&
				(found < 0 || node.End()-node.Pos() < nodes[found].End()-nodes[found].Pos()) {
				found = i
			}
		}
		return found
	}
	for _, comment := range comments {
		// A comment within a kept node keeps its place there; one in a kept
		// node's leading trivia leads its clone.
		if owner := pipingFlowCommentOwner(sourceFile, comment, clones); owner != nil {
			t.placePipingFlowComment(sourceFile, comment, owner, result, clones)
			continue
		}
		if i := innermost(comment, kept, (*ast.Node).End); i >= 0 {
			t.addPipingFlowComment(text, clones[kept[i]], comment, true)
			continue
		}
		// What is left of a step is its punctuation, so the comment follows
		// the step's operator: it leads the next piped operator, which keeps a
		// line comment off the comma, or else trails the operator itself.
		if i := innermost(comment, stepNodes, func(node *ast.Node) int { return scanner.SkipTrivia(text, node.End()) }); i >= 0 {
			if i+1 < piped {
				t.addPipingFlowComment(text, operators[i+1], comment, true)
			} else {
				t.addPipingFlowComment(text, operators[i], comment, false)
			}
			continue
		}
		t.addPipingFlowComment(text, result, comment, true)
	}
}

// retainPipingFlowComments re-attaches source comments to the synthesized
// clone of a collapsed flow. Comments inside the removed steps move to the
// replacement; every other comment stays with the innermost kept node that
// contains it. Comments outside target stay in the source text, which the
// replacement leaves untouched.
func (t *Tracker) retainPipingFlowComments(sourceFile *ast.SourceFile, target, visited, result *ast.Node, removed []*ast.Node, kept, replaced *ast.Node) {
	comments := sourceComments(sourceFile, scanner.GetTokenPosOfNode(target, sourceFile, false), target.End())
	if len(comments) == 0 {
		return
	}
	// Nodes built for the replacement have no source position; updated and
	// untouched nodes keep theirs, so they own the comments within their range.
	clones := make(map[*ast.Node]*ast.Node)
	replacedClone := result
	pairPipingFlowClones(visited, result, func(original, clone *ast.Node) {
		if original == replaced {
			replacedClone = clone
		}
		if original.Pos() >= 0 {
			clones[original] = clone
		}
	})
	text := sourceFile.Text()
	// The kept subject keeps its leading trivia, and a removed step takes its
	// text plus the trivia up to the next token.
	inKept := func(comment ast.CommentRange) bool {
		return kept != nil && kept.Pos() >= 0 && comment.Pos() >= kept.Pos() && comment.End() <= kept.End()
	}
	inRemoved := func(comment ast.CommentRange) bool {
		return slices.ContainsFunc(removed, func(node *ast.Node) bool {
			return node != nil && node.Pos() >= 0 && comment.Pos() >= node.Pos() && comment.End() <= scanner.SkipTrivia(text, node.End())
		})
	}
	for _, comment := range comments {
		if !inKept(comment) && inRemoved(comment) {
			t.addPipingFlowComment(text, replacedClone, comment, true)
			continue
		}
		owner := pipingFlowCommentOwner(sourceFile, comment, clones)
		if owner == nil {
			owner = visited
		}
		t.placePipingFlowComment(sourceFile, comment, owner, result, clones)
	}
}

// pairPipingFlowClones calls visit with each node of original and the node at
// the same place in clone, a deep clone of it.
func pairPipingFlowClones(original, clone *ast.Node, visit func(original, clone *ast.Node)) {
	visit(original, clone)
	originals, cloned := pipingFlowChildren(original), pipingFlowChildren(clone)
	if len(originals) == len(cloned) {
		for i := range originals {
			pairPipingFlowClones(originals[i], cloned[i], visit)
		}
	}
}

func pipingFlowChildren(node *ast.Node) []*ast.Node {
	var nodes []*ast.Node
	node.ForEachChild(func(child *ast.Node) bool {
		nodes = append(nodes, child)
		return false
	})
	return nodes
}

// pipingFlowCommentOwner returns the innermost kept source node, a key of
// clones, that contains comment, or nil. A kept node owns the text from its
// first token on. Its leading trivia belongs before it in its parent: a
// comment there must not end up between the node's first token and the rest,
// as in "return // comment\n value".
func pipingFlowCommentOwner(sourceFile *ast.SourceFile, comment ast.CommentRange, clones map[*ast.Node]*ast.Node) *ast.Node {
	var owner *ast.Node
	for original := range clones {
		if pipingFlowCommentInside(sourceFile, comment, original) && (owner == nil || original.End()-original.Pos() < owner.End()-owner.Pos()) {
			owner = original
		}
	}
	return owner
}

func pipingFlowCommentInside(sourceFile *ast.SourceFile, comment ast.CommentRange, node *ast.Node) bool {
	return node.Pos() >= 0 && comment.Pos() >= scanner.GetTokenPosOfNode(node, sourceFile, false) && comment.End() <= node.End()
}

// placePipingFlowComment attaches comment, owned by owner, to the clone of the
// nearest kept child of owner so the comment keeps its place; an owner without
// kept children around the comment takes it itself, and an owner that is not
// kept leaves it to result.
func (t *Tracker) placePipingFlowComment(sourceFile *ast.SourceFile, comment ast.CommentRange, owner, result *ast.Node, clones map[*ast.Node]*ast.Node) {
	text := sourceFile.Text()
	var before, after *ast.Node
	for _, child := range pipingFlowChildren(owner) {
		if clones[child] == nil {
			continue
		}
		if child.End() <= comment.Pos() {
			before = child
		} else if after == nil && scanner.GetTokenPosOfNode(child, sourceFile, false) >= comment.End() {
			after = child
		}
	}
	switch {
	case after != nil:
		t.addPipingFlowComment(text, clones[after], comment, true)
	case before != nil:
		t.addPipingFlowComment(text, clones[before], comment, false)
	case clones[owner] == nil:
		t.addPipingFlowComment(text, result, comment, true)
	case clones[owner].Kind == ast.KindBlock:
		// Function bodies skip the comments of their block node, so keep
		// the comment inside the braces on a placeholder statement.
		block := clones[owner].AsBlock()
		placeholder := t.NodeFactory.NewNotEmittedStatement()
		t.addPipingFlowComment(text, placeholder, comment, true)
		block.Statements = t.NewNodeList(append(slices.Clone(block.Statements.Nodes), placeholder))
	default:
		t.addPipingFlowComment(text, clones[owner], comment, true)
	}
}

// sourceComments lists the comments between start and end in source order.
// Tokens are skipped by their parsed extent, so comment-like text inside
// literals, templates and regular expressions is not reported.
func sourceComments(sourceFile *ast.SourceFile, start, end int) []ast.CommentRange {
	text := sourceFile.Text()
	s := scanner.NewScanner()
	s.SetSkipTrivia(false)
	s.SetText(text[:end])
	s.ResetPos(start)
	var comments []ast.CommentRange
	for token := s.Scan(); token != ast.KindEndOfFile; token = s.Scan() {
		switch token {
		case ast.KindSingleLineCommentTrivia, ast.KindMultiLineCommentTrivia:
			rest := strings.TrimLeft(text[s.TokenEnd():], " \t")
			newLine := strings.HasPrefix(rest, "\n") || strings.HasPrefix(rest, "\r")
			comments = append(comments, ast.CommentRange{TextRange: core.NewTextRange(s.TokenStart(), s.TokenEnd()), Kind: token, HasTrailingNewLine: newLine})
		case ast.KindWhitespaceTrivia, ast.KindNewLineTrivia, ast.KindConflictMarkerTrivia:
		default:
			if original := astnav.GetTokenAtPosition(sourceFile, s.TokenStart()); original != nil && original.End() > s.TokenEnd() {
				s.ResetPos(min(original.End(), end))
			}
		}
	}
	return comments
}

func (t *Tracker) addPipingFlowComment(text string, node *ast.Node, comment ast.CommentRange, leading bool) {
	body := text[comment.Pos()+2 : comment.End()]
	// A line comment always needs its line break, or it would swallow the code after it.
	newLine := true
	if comment.Kind == ast.KindMultiLineCommentTrivia {
		body = strings.TrimSuffix(body, "*/")
		newLine = comment.HasTrailingNewLine
	}
	if leading {
		t.AddSyntheticLeadingComment(node, comment.Kind, body, newLine)
	} else {
		t.AddSyntheticTrailingComment(node, comment.Kind, body, newLine)
	}
}

func isPipingFlowArgument(kind typeparser.TransformationKind) bool {
	switch kind {
	case typeparser.TransformationKindPipe, typeparser.TransformationKindPipeable, typeparser.TransformationKindEffectFn, typeparser.TransformationKindEffectFnUntraced:
		return true
	}
	return false
}

func nodeWithin(node, ancestor *ast.Node) bool {
	for node != nil {
		if node == ancestor {
			return true
		}
		node = node.Parent
	}
	return false
}
