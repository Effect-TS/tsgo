use std::sync::{Arc, OnceLock};

use ets_shim::P;
use ets_shim::ast::{Kind, Node, SourceFile};

use crate::TypeParser;

// go: internal/typeparser/node_index.go:12 NodeIndex 99277048983747de
// NodeIndex lists the nodes of one source file by kind, each kind in the
// order a recursive ForEachChild walk from the source file visits them (the
// source file first, then pre-order). A rule that walks the whole file only
// to act on nodes of a few kinds reads them here instead of walking again.
pub struct NodeIndex {
    sf: P<SourceFile>,
    // every node in walk order
    order: Box<[P<Node>]>,
    // subtree_end[k] is the position in order just past the last descendant of order[k]
    subtree_end: Box<[u32]>,
    // nonTypeOrder lists the nodes outside type nodes in walk order (see NonTypeOrder); built on first use
    //
    // Rust: a OnceLock, since the index is shared behind an Arc (Go fills a nil slice on first use).
    non_type_order: OnceLock<Box<[P<Node>]>>,
    // callsInEffect holds TypeParser.CallExpressionsInEffect of the file; built on first use
    calls_in_effect: OnceLock<Arc<[bool]>>,
    // every node but the source file in stack walk order (see StackOrder)
    stack_order: Box<[P<Node>]>,
    // nodes grouped by kind; the nodes of kind k are nodes[starts[k]..starts[k+1]].
    nodes: Box<[P<Node>]>,
    starts: Box<[u32]>,
}

impl NodeIndex {
    // go: internal/typeparser/node_index.go:30 NodeIndex.All 760099a8d02c9555
    // All returns every node of the file in walk order.
    pub fn all(&self) -> &[P<Node>] {
        &self.order
    }

    // go: internal/typeparser/node_index.go:38 NodeIndex.StackOrder e79f6267dbf011b0
    // StackOrder returns every node of the file but the source file in the order
    // a walk with an explicit stack visits them: the children of the source file
    // are pushed in order, and the last pushed node is visited next and pushes
    // its own children. That is the reverse of a post-order walk.
    pub fn stack_order(&self) -> &[P<Node>] {
        &self.stack_order
    }

    // go: internal/typeparser/node_index.go:45 NodeIndex.SubtreeEnd b5c337a4741c40b9
    // SubtreeEnd returns the position in All just past the last descendant of
    // the node at position pos. A walk over All that skips the children of that
    // node continues at SubtreeEnd(pos).
    pub fn subtree_end(&self, pos: usize) -> usize {
        self.subtree_end[pos] as usize
    }

    // go: internal/typeparser/node_index.go:52 NodeIndex.NonTypeOrder af6b4216fab272c5
    // NonTypeOrder returns, in walk order, the nodes a recursive walk visits when
    // it does not enter type nodes, except that it walks the expression of a
    // class's extends clause: the nodes whose types and references are values.
    pub fn non_type_order(&self) -> &[P<Node>] {
        self.non_type_order.get_or_init(|| self.collect_non_type_order())
    }

    // go: internal/typeparser/node_index.go:59 NodeIndex.collectNonTypeOrder 646175f73096bb18
    fn collect_non_type_order(&self) -> Box<[P<Node>]> {
        let mut nodes = Vec::with_capacity(self.order.len());
        // A class extends clause is entered only for its expression, the first
        // child of the clause: when the walk reaches the end of that expression,
        // it jumps past the rest of the clause.
        struct Jump {
            at: usize,
            to: usize,
        }
        let mut jumps: Vec<Jump> = Vec::new();
        let mut pos = 0;
        loop {
            while let Some(jump) = jumps.last()
                && jump.at == pos
            {
                pos = jump.to;
                jumps.pop();
            }
            if pos >= self.order.len() {
                return nodes.into_boxed_slice();
            }
            let node = self.order[pos];
            if ets_shim::ast::is_type_node(node) {
                if ets_shim::ast::is_expression_with_type_arguments_in_class_extends_clause(node) {
                    jumps.push(Jump { at: self.subtree_end(pos + 1), to: self.subtree_end(pos) });
                    pos += 1;
                    continue;
                }
                pos = self.subtree_end(pos);
                continue;
            }
            nodes.push(node);
            pos += 1;
        }
    }

    // go: internal/typeparser/node_index.go:90 NodeIndex.OfKind 3c21f6f74ba0239d
    // OfKind returns the nodes of kind in walk order.
    //
    // Rust: Go returns read-only views of its slices; here they are borrowed slices.
    pub fn of_kind(&self, kind: Kind) -> &[P<Node>] {
        let k = kind as usize;
        &self.nodes[self.starts[k] as usize..self.starts[k + 1] as usize]
    }
}

/// Rust-only: Go's recursive `collect` closure in `newNodeIndex`.
fn collect_pre_order(
    node: P<Node>,
    out: &mut Vec<P<Node>>,
    subtree_end: &mut Vec<u32>,
    post: &mut Vec<P<Node>>,
) -> bool {
    let pos = out.len();
    out.push(node);
    subtree_end.push(0);
    node.for_each_child(&mut |child| collect_pre_order(child, out, subtree_end, post));
    subtree_end[pos] = out.len() as u32;
    post.push(node);
    false
}

// go: internal/typeparser/node_index.go:94 newNodeIndex 60f19de332fff5f2
fn new_node_index(sf: P<SourceFile>) -> NodeIndex {
    let mut order = Vec::new();
    let mut subtree_end = Vec::new();
    let mut post_order = Vec::new();
    collect_pre_order(sf.as_node(), &mut order, &mut subtree_end, &mut post_order);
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
        subtree_end: subtree_end.into_boxed_slice(),
        non_type_order: OnceLock::new(),
        calls_in_effect: OnceLock::new(),
        stack_order: post_order.into_boxed_slice(),
        nodes: nodes.into_boxed_slice(),
        starts: starts.into_boxed_slice(),
    }
}

impl TypeParser<'_> {
    // go: internal/typeparser/node_index.go:134 TypeParser.NodeIndex 821a4f2bbf8880a9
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

impl TypeParser<'_> {
    // go: internal/typeparser/node_index.go:147 TypeParser.CallExpressionsInEffect 2434d2b5a1d14069
    // CallExpressionsInEffect reports, for each node of
    // NodeIndex(sf).OfKind(ast.KindCallExpression) in that order, whether
    // GetEffectContextFlags gives it EffectContextFlagInEffect. Rules that split
    // the calls of a file by Effect context read it instead of asking per call.
    pub fn call_expressions_in_effect(&mut self, sf: P<SourceFile>) -> Arc<[bool]> {
        let index = self.node_index(sf);
        if let Some(in_effect) = index.calls_in_effect.get() {
            return Arc::clone(in_effect);
        }
        let in_effect: Arc<[bool]> = index
            .of_kind(Kind::CallExpression)
            .iter()
            .map(|&node| {
                self.get_effect_context_flags(node).intersects(crate::EffectContextFlags::InEffect)
            })
            .collect();
        Arc::clone(index.calls_in_effect.get_or_init(|| in_effect))
    }
}
