package typeparser

import (
	"github.com/effect-ts/tsgo/internal/readonly"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// NodeIndex lists the nodes of one source file by kind, each kind in the
// order a recursive ForEachChild walk from the source file visits them (the
// source file first, then pre-order). A rule that walks the whole file only
// to act on nodes of a few kinds reads them here instead of walking again.
type NodeIndex struct {
	sf *ast.SourceFile
	// every node in walk order
	order []*ast.Node
	// subtreeEnd[k] is the position in order just past the last descendant of order[k]
	subtreeEnd []int32
	// nonTypeOrder lists the nodes outside type nodes in walk order (see NonTypeOrder); built on first use
	nonTypeOrder []*ast.Node
	// callsInEffect holds TypeParser.CallExpressionsInEffect of the file; built on first use
	callsInEffect []bool
	// every node but the source file in stack walk order (see StackOrder)
	stackOrder []*ast.Node
	// nodes grouped by kind; the nodes of kind k are nodes[starts[k]:starts[k+1]].
	nodes  []*ast.Node
	starts []int32
}

// All returns every node of the file in walk order.
func (i *NodeIndex) All() readonly.Slice[*ast.Node] {
	return readonly.New(i.order)
}

// StackOrder returns every node of the file but the source file in the order
// a walk with an explicit stack visits them: the children of the source file
// are pushed in order, and the last pushed node is visited next and pushes
// its own children. That is the reverse of a post-order walk.
func (i *NodeIndex) StackOrder() readonly.Slice[*ast.Node] {
	return readonly.New(i.stackOrder)
}

// SubtreeEnd returns the position in All just past the last descendant of
// the node at position pos. A walk over All that skips the children of that
// node continues at SubtreeEnd(pos).
func (i *NodeIndex) SubtreeEnd(pos int) int {
	return int(i.subtreeEnd[pos])
}

// NonTypeOrder returns, in walk order, the nodes a recursive walk visits when
// it does not enter type nodes, except that it walks the expression of a
// class's extends clause: the nodes whose types and references are values.
func (i *NodeIndex) NonTypeOrder() readonly.Slice[*ast.Node] {
	if i.nonTypeOrder == nil {
		i.nonTypeOrder = i.collectNonTypeOrder()
	}
	return readonly.New(i.nonTypeOrder)
}

func (i *NodeIndex) collectNonTypeOrder() []*ast.Node {
	nodes := make([]*ast.Node, 0, len(i.order))
	// A class extends clause is entered only for its expression, the first
	// child of the clause: when the walk reaches the end of that expression,
	// it jumps past the rest of the clause.
	type jump struct{ at, to int }
	var jumps []jump
	for pos := 0; ; {
		for len(jumps) > 0 && jumps[len(jumps)-1].at == pos {
			pos = jumps[len(jumps)-1].to
			jumps = jumps[:len(jumps)-1]
		}
		if pos >= len(i.order) {
			return nodes
		}
		node := i.order[pos]
		if ast.IsTypeNode(node) {
			if ast.IsExpressionWithTypeArgumentsInClassExtendsClause(node) {
				jumps = append(jumps, jump{at: i.SubtreeEnd(pos + 1), to: i.SubtreeEnd(pos)})
				pos++
				continue
			}
			pos = i.SubtreeEnd(pos)
			continue
		}
		nodes = append(nodes, node)
		pos++
	}
}

// OfKind returns the nodes of kind in walk order.
func (i *NodeIndex) OfKind(kind ast.Kind) readonly.Slice[*ast.Node] {
	return readonly.New(i.nodes[i.starts[kind]:i.starts[kind+1]])
}

func newNodeIndex(sf *ast.SourceFile) *NodeIndex {
	var order, postOrder []*ast.Node
	var subtreeEnd []int32
	var collect ast.Visitor
	collect = func(node *ast.Node) bool {
		pos := len(order)
		order = append(order, node)
		subtreeEnd = append(subtreeEnd, 0)
		//ets:ast-walk indexes every node of the file once for the rules that read it
		node.ForEachChild(collect)
		subtreeEnd[pos] = int32(len(order))
		postOrder = append(postOrder, node)
		return false
	}
	collect(sf.AsNode())
	// The source file is last in post-order; the stack order leaves it out.
	stackOrder := make([]*ast.Node, 0, len(postOrder)-1)
	for k := len(postOrder) - 2; k >= 0; k-- {
		stackOrder = append(stackOrder, postOrder[k])
	}
	kinds := int(ast.KindCount) + 1
	starts := make([]int32, kinds+1)
	for _, node := range order {
		starts[node.Kind+1]++
	}
	for k := range kinds {
		starts[k+1] += starts[k]
	}
	next := make([]int32, len(starts))
	copy(next, starts)
	nodes := make([]*ast.Node, len(order))
	for _, node := range order {
		nodes[next[node.Kind]] = node
		next[node.Kind]++
	}
	return &NodeIndex{sf: sf, order: order, subtreeEnd: subtreeEnd, stackOrder: stackOrder, nodes: nodes, starts: starts}
}

// NodeIndex returns the node index of sf. Only the index of the file the
// rules last asked for is kept: the rules of one file run in a row.
func (tp *TypeParser) NodeIndex(sf *ast.SourceFile) *NodeIndex {
	if index := tp.links.nodeIndex; index != nil && index.sf == sf {
		return index
	}
	index := newNodeIndex(sf)
	tp.links.nodeIndex = index
	return index
}

// CallExpressionsInEffect reports, for each node of
// NodeIndex(sf).OfKind(ast.KindCallExpression) in that order, whether
// GetEffectContextFlags gives it EffectContextFlagInEffect. Rules that split
// the calls of a file by Effect context read it instead of asking per call.
func (tp *TypeParser) CallExpressionsInEffect(sf *ast.SourceFile) readonly.Slice[bool] {
	index := tp.NodeIndex(sf)
	if index.callsInEffect == nil {
		calls := index.OfKind(ast.KindCallExpression)
		inEffect := make([]bool, calls.Len())
		for k, node := range calls.All() {
			inEffect[k] = tp.GetEffectContextFlags(node)&EffectContextFlagInEffect != 0
		}
		index.callsInEffect = inEffect
	}
	return readonly.New(index.callsInEffect)
}
