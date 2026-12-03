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

// OfKind returns the nodes of kind in walk order.
func (i *NodeIndex) OfKind(kind ast.Kind) readonly.Slice[*ast.Node] {
	return readonly.New(i.nodes[i.starts[kind]:i.starts[kind+1]])
}

func newNodeIndex(sf *ast.SourceFile) *NodeIndex {
	var order, postOrder []*ast.Node
	var collect ast.Visitor
	collect = func(node *ast.Node) bool {
		order = append(order, node)
		//ets:ast-walk indexes every node of the file once for the rules that read it
		node.ForEachChild(collect)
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
	return &NodeIndex{sf: sf, order: order, stackOrder: stackOrder, nodes: nodes, starts: starts}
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
