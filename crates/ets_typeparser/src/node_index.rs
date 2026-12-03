use std::sync::Arc;

use ets_shim::P;
use ets_shim::ast::{Kind, Node, SourceFile};

use crate::TypeParser;

// go: internal/typeparser/node_index.go:12 NodeIndex 82566c8d1450b58c
// NodeIndex lists the nodes of one source file by kind, each kind in the
// order a recursive ForEachChild walk from the source file visits them (the
// source file first, then pre-order). A rule that walks the whole file only
// to act on nodes of a few kinds reads them here instead of walking again.
pub struct NodeIndex {
    sf: P<SourceFile>,
    // every node in walk order
    order: Box<[P<Node>]>,
    // every node but the source file in stack walk order (see StackOrder)
    stack_order: Box<[P<Node>]>,
    // nodes grouped by kind; the nodes of kind k are nodes[starts[k]..starts[k+1]].
    nodes: Box<[P<Node>]>,
    starts: Box<[u32]>,
}

impl NodeIndex {
    // go: internal/typeparser/node_index.go:24 NodeIndex.All 760099a8d02c9555
    // All returns every node of the file in walk order.
    pub fn all(&self) -> &[P<Node>] {
        &self.order
    }

    // go: internal/typeparser/node_index.go:32 NodeIndex.StackOrder e79f6267dbf011b0
    // StackOrder returns every node of the file but the source file in the order
    // a walk with an explicit stack visits them: the children of the source file
    // are pushed in order, and the last pushed node is visited next and pushes
    // its own children. That is the reverse of a post-order walk.
    pub fn stack_order(&self) -> &[P<Node>] {
        &self.stack_order
    }

    // go: internal/typeparser/node_index.go:37 NodeIndex.OfKind 3c21f6f74ba0239d
    // OfKind returns the nodes of kind in walk order.
    //
    // Rust: Go returns read-only views of its slices; here they are borrowed slices.
    pub fn of_kind(&self, kind: Kind) -> &[P<Node>] {
        let k = kind as usize;
        &self.nodes[self.starts[k] as usize..self.starts[k + 1] as usize]
    }
}

/// Rust-only: Go's recursive `collect` closure in `newNodeIndex`.
fn collect_pre_order(node: P<Node>, out: &mut Vec<P<Node>>, post: &mut Vec<P<Node>>) -> bool {
    out.push(node);
    node.for_each_child(&mut |child| collect_pre_order(child, out, post));
    post.push(node);
    false
}

// go: internal/typeparser/node_index.go:41 newNodeIndex c8b1da9fdc752f98
fn new_node_index(sf: P<SourceFile>) -> NodeIndex {
    let mut order = Vec::new();
    let mut post_order = Vec::new();
    collect_pre_order(sf.as_node(), &mut order, &mut post_order);
    // The source file is last in post-order; the stack order leaves it out.
    post_order.pop();
    post_order.reverse();
    let kinds = Kind::Count as usize + 1;
    let mut starts = vec![0u32; kinds + 1];
    for node in &order {
        starts[node.kind() as usize + 1] += 1;
    }
    for k in 0..kinds {
        starts[k + 1] += starts[k];
    }
    let mut next = starts.clone();
    let mut nodes = vec![sf.as_node(); order.len()];
    for &node in &order {
        let slot = &mut next[node.kind() as usize];
        nodes[*slot as usize] = node;
        *slot += 1;
    }
    NodeIndex {
        sf,
        order: order.into_boxed_slice(),
        stack_order: post_order.into_boxed_slice(),
        nodes: nodes.into_boxed_slice(),
        starts: starts.into_boxed_slice(),
    }
}

impl TypeParser<'_> {
    // go: internal/typeparser/node_index.go:77 TypeParser.NodeIndex 821a4f2bbf8880a9
    // NodeIndex returns the node index of sf. Only the index of the file the
    // rules last asked for is kept: the rules of one file run in a row.
    pub fn node_index(&self, sf: P<SourceFile>) -> Arc<NodeIndex> {
        if let Some(index) = self.links().node_index.as_ref()
            && index.sf == sf
        {
            return Arc::clone(index);
        }
        let index = Arc::new(new_node_index(sf));
        self.links().node_index = Some(Arc::clone(&index));
        index
    }
}
