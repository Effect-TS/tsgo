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
	// nodes grouped by kind; the nodes of kind k are nodes[starts[k]:starts[k+1]].
	nodes  []*ast.Node
	starts []int32
}

// All returns every node of the file in walk order.
func (i *NodeIndex) All() readonly.Slice[*ast.Node] {
	return readonly.New(i.order)
}

// OfKind returns the nodes of kind in walk order.
func (i *NodeIndex) OfKind(kind ast.Kind) readonly.Slice[*ast.Node] {
	return readonly.New(i.nodes[i.starts[kind]:i.starts[kind+1]])
}

func newNodeIndex(sf *ast.SourceFile) *NodeIndex {
	var order []*ast.Node
	var collect ast.Visitor
	collect = func(node *ast.Node) bool {
		order = append(order, node)
		//ets:ast-walk indexes every node of the file once for the rules that read it
		node.ForEachChild(collect)
		return false
	}
	collect(sf.AsNode())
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
	return &NodeIndex{sf: sf, order: order, nodes: nodes, starts: starts}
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
