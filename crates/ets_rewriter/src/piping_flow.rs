use std::cell::Cell;
use std::rc::Rc;

use ets_shim::ast::{
    self, CallExpression, CommentRange, Kind, Node, NodeFactory, NodeFlags, NodeList, NodeVisitor,
    NodeVisitorHooks, SourceFile,
};
use ets_shim::astnav;
use ets_shim::core::{P, TextRange};
use ets_shim::scanner;
use ets_typeparser::{PipingFlow, PipingFlowTransformation, TransformationKind};
use rustc_hash::FxHashMap;

use crate::*;

// go: internal/rewriter/piping_flow.go:17 PipingFlowTransformationReplacement 7fea11d78d091f40
// PipingFlowTransformationReplacement describes a replacement operator in its
// normalized, pipeable form. A nil Arguments list represents a bare operator;
// a non-nil list represents a call, including an explicit zero-argument call.
#[derive(Clone, Copy, Default)]
pub struct PipingFlowTransformationReplacement {
    pub callee: Option<P<Node>>,
    pub type_arguments: Option<P<NodeList>>,
    pub arguments: Option<P<NodeList>>,
}

/// Rust-only: the message of the parsed-node position reads below.
const PARSED_NODE: &str = "a piping flow argument is a parsed node";

impl Tracker {
    // go: internal/rewriter/piping_flow.go:28 Tracker.ReplacePipingFlowPrefix 535001474c35ec88
    // ReplacePipingFlowPrefix replaces the subject and the requested leading
    // transformations with a complete replacement expression while retaining any
    // transformations that follow the prefix. It edits nothing and returns false
    // when the prefix ends in an Effect.fn step, whose subject is a function body
    // rather than an expression.
    //
    // Rust: Go's nil receiver check has no counterpart (`&mut self`).
    pub fn replace_piping_flow_prefix(
        &mut self,
        source_file: Option<P<SourceFile>>,
        flow: Option<&PipingFlow>,
        transformation_count: i64,
        replacement_subject: Option<P<Node>>,
    ) -> bool {
        let (Some(source_file), Some(flow), Some(replacement_subject)) =
            (source_file, flow, replacement_subject)
        else {
            return false;
        };
        if transformation_count <= 0 || transformation_count > flow.transformations().len() {
            return false;
        }

        let last = flow.transformations().at(transformation_count - 1);
        let transformation_node = piping_flow_transformation_node(last);
        let target = match last.kind() {
            TransformationKind::Call
            | TransformationKind::DataFirst
            | TransformationKind::DataLast
            | TransformationKind::CallWithOptionals => transformation_node,
            TransformationKind::Pipe => {
                return self.replace_function_pipe_prefix(
                    source_file,
                    transformation_node,
                    replacement_subject,
                );
            }
            TransformationKind::Pipeable => {
                return self.replace_method_pipe_prefix(
                    source_file,
                    transformation_node,
                    replacement_subject,
                );
            }
            _ => return false,
        };
        let Some(target) = target else {
            return false;
        };

        ast::set_parent_in_children(replacement_subject);
        self.replace_node(source_file, Some(target), Some(replacement_subject), None);
        true
    }

    // go: internal/rewriter/piping_flow.go:64 Tracker.replaceFunctionPipePrefix 9d17d69439eb00d6
    pub(crate) fn replace_function_pipe_prefix(
        &mut self,
        source_file: P<SourceFile>,
        last_transformation: Option<P<Node>>,
        replacement_subject: P<Node>,
    ) -> bool {
        let (call_node, call, argument_index) = containing_call_argument(last_transformation);
        let (Some(call_node), Some(call)) = (call_node, call) else {
            return false;
        };
        if argument_index < 1 {
            return false;
        }

        let f = &self.tracker.node_factory;
        let remaining_arguments =
            clone_node_list_nodes_from(f, Some(call.arguments()), argument_index + 1);
        let mut replacement = replacement_subject;
        if !remaining_arguments.is_empty() {
            let value_types = pipe_value_types_of(call, TransformationKind::Pipe);
            if value_types.layout == PipeTypeArgumentsLayout::TypeArgumentsNotPerValue {
                return false;
            }
            let type_arguments = value_types.clone_from(f, value_types.produced_by(argument_index));
            let mut arguments = vec![replacement_subject];
            arguments.extend(remaining_arguments);
            replacement = f.new_call_expression(
                f.deep_clone_node(Some(call.expression())).unwrap(),
                f.deep_clone_node(call.question_dot_token()),
                type_arguments,
                f.new_node_list(arguments),
                call_node.flags(),
            );
        }
        ast::set_parent_in_children(replacement);
        self.replace_node(source_file, Some(call_node), Some(replacement), None);
        true
    }

    // go: internal/rewriter/piping_flow.go:92 Tracker.replaceMethodPipePrefix 5120172dfedc296d
    // Rust: Go's `AsPropertyAccessExpression` panics on another kind, as tsrs's does; the name is never nil.
    pub(crate) fn replace_method_pipe_prefix(
        &mut self,
        source_file: P<SourceFile>,
        last_transformation: Option<P<Node>>,
        replacement_subject: P<Node>,
    ) -> bool {
        let (call_node, call, argument_index) = containing_call_argument(last_transformation);
        let (Some(call_node), Some(call)) = (call_node, call) else {
            return false;
        };
        if argument_index < 0 {
            return false;
        }
        let access = call.expression().as_property_access_expression();

        let f = &self.tracker.node_factory;
        let remaining_arguments =
            clone_node_list_nodes_from(f, Some(call.arguments()), argument_index + 1);
        let mut replacement = replacement_subject;
        if !remaining_arguments.is_empty() {
            let value_types = pipe_value_types_of(call, TransformationKind::Pipeable);
            if value_types.layout == PipeTypeArgumentsLayout::TypeArgumentsNotPerValue {
                return false;
            }
            let type_arguments = value_types.clone_from(f, value_types.produced_by(argument_index));
            let replacement_access = f.new_property_access_expression(
                replacement_subject,
                f.deep_clone_node(access.question_dot_token()),
                f.deep_clone_node(Some(access.name())).unwrap(),
                call.expression().flags(),
            );
            replacement = f.new_call_expression(
                replacement_access,
                f.deep_clone_node(call.question_dot_token()),
                type_arguments,
                f.new_node_list(remaining_arguments),
                call_node.flags(),
            );
        }
        ast::set_parent_in_children(replacement);
        self.replace_node(source_file, Some(call_node), Some(replacement), None);
        true
    }

    // go: internal/rewriter/piping_flow.go:137 Tracker.PipingFlowPrefixExpression 47003e103607493c
    // PipingFlowPrefixExpression returns a new expression, cloned from the source,
    // that evaluates the flow's subject and its first count transformations. It
    // covers the prefixes TransformationInputNode has no node for: a prefix that
    // ends inside x.pipe(...) or pipe(x, ...) after the first step becomes the
    // receiver or first argument with the earlier pipe arguments, and with the
    // pipe call's type arguments for those positions. It returns nil when the
    // prefix has no expression form: an Effect.fn step, an optional chain, or
    // pipe type arguments that do not follow pipe's positional layout.
    //
    // Rust: Go's nil receiver check has no counterpart (`&self`). Go's `AsPropertyAccessExpression` is only
    // reached after the kind check.
    pub fn piping_flow_prefix_expression(
        &self,
        flow: Option<&PipingFlow>,
        count: i64,
    ) -> Option<P<Node>> {
        let flow = flow?;
        if count < 0 || count > flow.transformations().len() {
            return None;
        }
        let f = &self.tracker.node_factory;
        if count == flow.transformations().len() {
            return f.deep_clone_node(Some(flow.node()));
        }
        if let Some(input) = PipingFlow::transformation_input_node(Some(flow), count) {
            return f.deep_clone_node(Some(input));
        }
        let next = flow.transformations().at(count);
        if next.kind() != TransformationKind::Pipe && next.kind() != TransformationKind::Pipeable {
            return None;
        }
        let (_, call, argument_index) =
            containing_call_argument(piping_flow_transformation_node(next));
        let call = call?;
        if call.question_dot_token().is_some() {
            return None;
        }
        if next.kind() == TransformationKind::Pipe {
            if argument_index < 1 {
                return None;
            }
            if argument_index == 1 {
                return f.deep_clone_node(Some(call.arguments().nodes()[0]));
            }
            let value_types = pipe_value_types_of(call, TransformationKind::Pipe);
            if value_types.layout == PipeTypeArgumentsLayout::TypeArgumentsNotPerValue {
                return None;
            }
            return Some(f.new_call_expression(
                f.deep_clone_node(Some(call.expression())).unwrap(),
                None,
                value_types.clone_through(f, value_types.produced_by(argument_index - 1)),
                f.new_node_list(clone_nodes(
                    f,
                    &call.arguments().nodes()[..argument_index as usize],
                )),
                NodeFlags::None,
            ));
        }
        if argument_index < 0 || !ast::is_property_access_expression(call.expression()) {
            return None;
        }
        let access = call.expression().as_property_access_expression();
        if access.question_dot_token().is_some() {
            return None;
        }
        let receiver = f.deep_clone_node(Some(access.expression())).unwrap();
        if argument_index == 0 {
            return Some(receiver);
        }
        let value_types = pipe_value_types_of(call, TransformationKind::Pipeable);
        if value_types.layout == PipeTypeArgumentsLayout::TypeArgumentsNotPerValue {
            return None;
        }
        Some(f.new_call_expression(
            f.new_property_access_expression(
                receiver,
                None,
                f.deep_clone_node(Some(access.name())).unwrap(),
                NodeFlags::None,
            ),
            None,
            value_types.clone_through(f, value_types.produced_by(argument_index - 1)),
            f.new_node_list(clone_nodes(f, &call.arguments().nodes()[..argument_index as usize])),
            NodeFlags::None,
        ))
    }
}

// go: internal/rewriter/piping_flow.go:198 pipeTypeArgumentsLayout f695c4f0340718aa
// go: internal/rewriter/piping_flow.go:200 pipeWithoutTypeArguments 30d14e16f41c9cbd
#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub(crate) enum PipeTypeArgumentsLayout {
    WithoutTypeArguments,
    TypeArgumentPerValue,
    TypeArgumentsNotPerValue,
}

// go: internal/rewriter/piping_flow.go:206 pipeValueTypes f13a48cbb1a0b9ab
pub(crate) struct PipeValueTypes {
    pub(crate) layout: PipeTypeArgumentsLayout,
    pub(crate) values: &'static [P<Node>],
    pub(crate) first_argument_output: i64,
}

// go: internal/rewriter/piping_flow.go:212 pipeValueTypesOf 9226a05114508345
// Rust: tsrs's call arguments are never nil.
pub(crate) fn pipe_value_types_of(
    call: &'static CallExpression,
    kind: TransformationKind,
) -> PipeValueTypes {
    let mut first_argument_output = 0;
    if kind == TransformationKind::Pipeable {
        first_argument_output = 1;
    }
    let Some(type_arguments) = call.type_arguments() else {
        return PipeValueTypes {
            layout: PipeTypeArgumentsLayout::WithoutTypeArguments,
            values: &[],
            first_argument_output,
        };
    };
    if type_arguments.nodes().len() as i64
        != first_argument_output + call.arguments().nodes().len() as i64
    {
        return PipeValueTypes {
            layout: PipeTypeArgumentsLayout::TypeArgumentsNotPerValue,
            values: &[],
            first_argument_output,
        };
    }
    PipeValueTypes {
        layout: PipeTypeArgumentsLayout::TypeArgumentPerValue,
        values: type_arguments.nodes(),
        first_argument_output,
    }
}

impl PipeValueTypes {
    // go: internal/rewriter/piping_flow.go:226 pipeValueTypes.producedBy e822f2bec50010c0
    pub(crate) fn produced_by(&self, argument_index: i64) -> i64 {
        self.first_argument_output + argument_index
    }

    // go: internal/rewriter/piping_flow.go:230 pipeValueTypes.cloneFrom a52aa74b07ac2eab
    // Rust: takes the tracker's factory (Go: the tracker, for its embedded factory).
    pub(crate) fn clone_from(&self, f: &NodeFactory, value: i64) -> Option<P<NodeList>> {
        if self.layout != PipeTypeArgumentsLayout::TypeArgumentPerValue {
            return None;
        }
        Some(f.new_node_list(clone_nodes(f, &self.values[value as usize..])))
    }

    // go: internal/rewriter/piping_flow.go:237 pipeValueTypes.cloneThrough bd7c35d08792537b
    // Rust: takes the tracker's factory (Go: the tracker, for its embedded factory).
    pub(crate) fn clone_through(&self, f: &NodeFactory, value: i64) -> Option<P<NodeList>> {
        if self.layout != PipeTypeArgumentsLayout::TypeArgumentPerValue {
            return None;
        }
        Some(f.new_node_list(clone_nodes(f, &self.values[..=(value as usize)])))
    }
}

// go: internal/rewriter/piping_flow.go:244 containingCallArgument 9b75000f48a347d8
// Rust: the call is returned both as its node and as its `CallExpression` data (Go's `*ast.Node` and
// `*ast.CallExpression`); tsrs's call arguments are never nil.
pub(crate) fn containing_call_argument(
    node: Option<P<Node>>,
) -> (Option<P<Node>>, Option<&'static CallExpression>, i64) {
    let mut child = node;
    while let Some(c) = child {
        let Some(parent) = c.parent() else {
            break;
        };
        if ast::is_call_expression(parent) {
            let call = parent.as_call_expression();
            for (index, &argument) in call.arguments().nodes().iter().enumerate() {
                if argument == c {
                    return (Some(parent), Some(call), index as i64);
                }
            }
        }
        child = Some(parent);
    }
    (None, None, -1)
}

// go: internal/rewriter/piping_flow.go:268 PipingFlowTransformationNode e6801f9181587b56
// PipingFlowTransformationNode returns the node that ReplacePipingFlowTransformation
// rewrites for transformation, and that ReplacePipingFlowPrefix rewrites when
// transformation ends a call-like prefix: the call that applies it, or the
// operator itself for a pipe argument. Edits reprint it, so a fix that must
// keep comments checks this node for them.
pub fn piping_flow_transformation_node_exported(
    transformation: &PipingFlowTransformation,
) -> Option<P<Node>> {
    piping_flow_transformation_node(transformation)
}

// go: internal/rewriter/piping_flow.go:272 pipingFlowTransformationNode e65a96579a63800e
// Rust: tsrs's transformation callee is never nil; calls are returned as their nodes.
pub(crate) fn piping_flow_transformation_node(
    transformation: &PipingFlowTransformation,
) -> Option<P<Node>> {
    let mut call = call_expression_for_callee(Some(transformation.callee()));
    if transformation.kind() == TransformationKind::Call {
        // Curried factories decompose into a factory call and a trailing
        // application; the replaced node is the outermost applied call.
        call = ets_typeparser::applied_call_expression(call);
    }
    if call.is_some() {
        return call;
    }
    Some(transformation.callee())
}

// go: internal/rewriter/piping_flow.go:288 callExpressionForCallee d2506a6002f6283c
// Rust: returns the call node (Go's `*ast.CallExpression`).
pub(crate) fn call_expression_for_callee(callee: Option<P<Node>>) -> Option<P<Node>> {
    let callee = callee?;
    let parent = callee.parent()?;
    if !ast::is_call_expression(parent) {
        return None;
    }
    if parent.as_call_expression().expression() != callee {
        return None;
    }
    Some(parent)
}

impl Tracker {
    // go: internal/rewriter/piping_flow.go:301 Tracker.RemoveTrailingPipingFlowTransformation 4be38ba26b227447
    // RemoveTrailingPipingFlowTransformation removes the last step while retaining
    // its input and any earlier transformations. Unsupported flows produce no edits.
    pub fn remove_trailing_piping_flow_transformation(
        &mut self,
        sf: Option<P<SourceFile>>,
        flow: Option<&PipingFlow>,
    ) -> bool {
        let (Some(sf), Some(flow)) = (sf, flow) else {
            return false;
        };
        if flow.transformations().len() == 0 {
            return false;
        }
        let last = flow.transformations().len() - 1;
        let terminal = flow.transformations().at(last);
        if terminal.callee().flags().contains(NodeFlags::OptionalChain) {
            return false;
        }
        match terminal.kind() {
            TransformationKind::DataFirst
            | TransformationKind::DataLast
            | TransformationKind::Call => {
                let Some(call) = call_expression_for_callee(Some(terminal.callee())) else {
                    return false;
                };
                if call.flags().contains(NodeFlags::OptionalChain) {
                    return false;
                }
                let mut call_node = call;
                if terminal.kind() == TransformationKind::Call {
                    while call_node != flow.node() {
                        let mut applied = call_node;
                        while let Some(parent) = applied.parent() {
                            if parent.kind() != Kind::ParenthesizedExpression {
                                break;
                            }
                            applied = parent;
                        }
                        let Some(parent) = applied.parent() else {
                            break;
                        };
                        if !ast::is_call_expression(parent)
                            || parent.as_call_expression().expression() != applied
                        {
                            break;
                        }
                        call_node = parent;
                        if call_node.flags().contains(NodeFlags::OptionalChain) {
                            return false;
                        }
                    }
                }
                let mut input = PipingFlow::transformation_input_node(Some(flow), last);
                if terminal.kind() == TransformationKind::Call {
                    let call = call_node.as_call_expression();
                    if call.arguments().nodes().len() != 1 {
                        return false;
                    }
                    input = Some(call.arguments().nodes()[0]);
                }
                let Some(input) = input else {
                    return false;
                };
                self.replace_node(sf, Some(call_node), Some(input), None);
                true
            }

            TransformationKind::Pipe | TransformationKind::Pipeable => {
                let Some(node) = piping_flow_transformation_node(terminal) else {
                    return false;
                };
                if node.flags().contains(NodeFlags::OptionalChain) {
                    return false;
                }
                let (call_node, call, index) = containing_call_argument(Some(node));
                let (Some(call_node), Some(call)) = (call_node, call) else {
                    return false;
                };
                if index < 0 || call_node.flags().contains(NodeFlags::OptionalChain) {
                    return false;
                }
                let index = index as usize;
                let arguments = call.arguments().nodes();
                let mut minimum = 1;
                if terminal.kind() == TransformationKind::Pipe {
                    minimum = 2;
                }
                if arguments.len() == minimum {
                    let mut input = None;
                    if terminal.kind() == TransformationKind::Pipe {
                        input = Some(arguments[0]);
                    } else if ast::is_property_access_expression(call.expression()) {
                        input =
                            Some(call.expression().as_property_access_expression().expression());
                    }
                    let Some(input) = input else {
                        return false;
                    };
                    self.replace_node(sf, Some(call_node), Some(input), None);
                    return true;
                }
                let span;
                if index < arguments.len() - 1 {
                    span = TextRange::new(
                        scanner::get_token_pos_of_node(arguments[index], sf, false),
                        scanner::get_token_pos_of_node(arguments[index + 1], sf, false),
                    );
                } else if index > 0 {
                    let span_pos = arguments[index - 1].end().expect_source(PARSED_NODE);
                    let span_end = arguments[index].end().expect_source(PARSED_NODE);
                    span = TextRange::new(span_pos, span_end);
                    let start = scanner::get_token_pos_of_node(arguments[index], sf, false);
                    let text = sf.text();
                    let trivia = &text[span_pos as usize..start as usize];
                    if trivia.contains("//") || trivia.contains("/*") {
                        let separator = scanner::skip_trivia(text, span_pos);
                        if separator >= start || text.as_bytes()[separator as usize] != b',' {
                            return false;
                        }
                        let bytes = text.as_bytes();
                        let mut trim_start = start;
                        while trim_start > span_pos
                            && (trim_start - 1 == separator
                                || bytes[trim_start as usize - 1] == b' '
                                || bytes[trim_start as usize - 1] == b'\t')
                        {
                            trim_start -= 1;
                        }
                        self.delete_range(sf, TextRange::new(trim_start, span_end));
                        if separator < trim_start {
                            self.delete_range(sf, TextRange::new(separator, separator + 1));
                        }
                        return true;
                    }
                } else {
                    return false;
                }
                self.delete_range(sf, span);
                true
            }
            _ => false,
        }
    }

    // go: internal/rewriter/piping_flow.go:410 Tracker.ReplacePipingFlowTransformation 5e90f24f36b631e5
    // ReplacePipingFlowTransformation replaces a transformation while preserving
    // how its input is applied in source: as a pipe argument, a data-first or
    // data-last argument, or a unary/curried application. A call with optional
    // arguments keeps them after the input.
    //
    // Rust: Go's `AsCallExpression` panics on another kind, as tsrs's does; tsrs's call arguments are never nil.
    pub fn replace_piping_flow_transformation(
        &mut self,
        source_file: Option<P<SourceFile>>,
        transformation: Option<&PipingFlowTransformation>,
        replacement: PipingFlowTransformationReplacement,
    ) -> bool {
        let (Some(source_file), Some(transformation), Some(callee)) =
            (source_file, transformation, replacement.callee)
        else {
            return false;
        };
        let Some(transformation_node) = piping_flow_transformation_node(transformation) else {
            return false;
        };

        match transformation.kind() {
            TransformationKind::Pipe
            | TransformationKind::Pipeable
            | TransformationKind::EffectFn
            | TransformationKind::EffectFnUntraced => {
                let replacement_node = self.piping_flow_operator(replacement);
                ast::set_parent_in_children(replacement_node);
                self.replace_node(
                    source_file,
                    Some(transformation_node),
                    Some(replacement_node),
                    None,
                );
                true
            }

            TransformationKind::DataFirst | TransformationKind::DataLast => {
                let call = transformation_node.as_call_expression();
                if call.arguments().nodes().is_empty() {
                    return false;
                }
                let f = &self.tracker.node_factory;
                let mut arguments = clone_node_list_nodes(f, replacement.arguments);
                let mut subject_index = 0;
                if transformation.kind() == TransformationKind::DataLast {
                    subject_index = call.arguments().nodes().len() - 1;
                }
                let subject =
                    f.deep_clone_node(Some(call.arguments().nodes()[subject_index])).unwrap();
                if transformation.kind() == TransformationKind::DataFirst {
                    arguments.insert(0, subject);
                } else {
                    arguments.push(subject);
                }
                let replacement_node = f.new_call_expression(
                    callee,
                    None,
                    replacement.type_arguments,
                    f.new_node_list(arguments),
                    NodeFlags::None,
                );
                ast::set_parent_in_children(replacement_node);
                self.replace_node(
                    source_file,
                    Some(transformation_node),
                    Some(replacement_node),
                    None,
                );
                true
            }

            TransformationKind::Call => {
                let call = transformation_node.as_call_expression();
                if call.arguments().nodes().len() != 1 {
                    return false;
                }
                let operator = self.piping_flow_operator(replacement);
                let f = &self.tracker.node_factory;
                let replacement_node = f.new_call_expression(
                    operator,
                    None,
                    None,
                    f.new_node_list(vec![
                        f.deep_clone_node(Some(call.arguments().nodes()[0])).unwrap(),
                    ]),
                    NodeFlags::None,
                );
                ast::set_parent_in_children(replacement_node);
                self.replace_node(
                    source_file,
                    Some(transformation_node),
                    Some(replacement_node),
                    None,
                );
                true
            }

            TransformationKind::CallWithOptionals => {
                let call = transformation_node.as_call_expression();
                if call.arguments().nodes().len() < 2 {
                    return false;
                }
                let operator = self.piping_flow_operator(replacement);
                let f = &self.tracker.node_factory;
                let replacement_node = f.new_call_expression(
                    operator,
                    None,
                    None,
                    clone_node_list(f, Some(call.arguments())).unwrap(),
                    NodeFlags::None,
                );
                ast::set_parent_in_children(replacement_node);
                self.replace_node(
                    source_file,
                    Some(transformation_node),
                    Some(replacement_node),
                    None,
                );
                true
            }
        }
    }

    // go: internal/rewriter/piping_flow.go:497 Tracker.pipingFlowOperator 0acac1ed78187157
    pub(crate) fn piping_flow_operator(
        &self,
        replacement: PipingFlowTransformationReplacement,
    ) -> P<Node> {
        piping_flow_operator(&self.tracker.node_factory, replacement)
    }
}

// go: internal/rewriter/piping_flow.go:497 Tracker.pipingFlowOperator 0acac1ed78187157
// Rust: the body over the tracker's factory, so that the visitor of `collapse_piping_flow_transformations` (a
// `'static` closure, which cannot borrow the tracker) can call it. Callers check that the callee is set, as Go's
// do. tsrs's call expressions always have an argument list: Go's nil `Arguments` next to type arguments is an
// empty list (both print `()`).
pub(crate) fn piping_flow_operator(
    f: &NodeFactory,
    replacement: PipingFlowTransformationReplacement,
) -> P<Node> {
    let callee = replacement.callee.expect("the replacement callee is checked by the caller");
    if replacement.arguments.is_none() && replacement.type_arguments.is_none() {
        return callee;
    }
    f.new_call_expression(
        callee,
        None,
        replacement.type_arguments,
        replacement.arguments.unwrap_or_else(|| f.new_node_list(Vec::new())),
        NodeFlags::None,
    )
}

// go: internal/rewriter/piping_flow.go:510 cloneNodeListNodes 880d23782a2d3d7a
// Rust: takes the tracker's factory (Go: the tracker, for its embedded factory); nil and empty are one `Vec`.
pub(crate) fn clone_node_list_nodes(f: &NodeFactory, list: Option<P<NodeList>>) -> Vec<P<Node>> {
    let Some(list) = list else {
        return Vec::new();
    };
    clone_nodes(f, list.nodes())
}

// go: internal/rewriter/piping_flow.go:517 cloneNodes d8997d85feb57658
// Rust: takes the tracker's factory (Go: the tracker, for its embedded factory).
pub(crate) fn clone_nodes(f: &NodeFactory, list: &[P<Node>]) -> Vec<P<Node>> {
    list.iter().map(|&node| f.deep_clone_node(Some(node)).unwrap()).collect()
}

// go: internal/rewriter/piping_flow.go:525 cloneNodeListNodesFrom 5397691c927fff14
pub(crate) fn clone_node_list_nodes_from(
    f: &NodeFactory,
    list: Option<P<NodeList>>,
    start: i64,
) -> Vec<P<Node>> {
    let Some(list) = list else {
        return Vec::new();
    };
    if start >= list.nodes().len() as i64 {
        return Vec::new();
    }
    list.nodes()[start as usize..]
        .iter()
        .map(|&node| f.deep_clone_node(Some(node)).unwrap())
        .collect()
}

// go: internal/rewriter/piping_flow.go:536 cloneNodeList a65c5a709c756d5b
pub(crate) fn clone_node_list(f: &NodeFactory, list: Option<P<NodeList>>) -> Option<P<NodeList>> {
    let list = list?;
    Some(f.new_node_list(clone_node_list_nodes(f, Some(list))))
}

impl Tracker {
    // go: internal/rewriter/piping_flow.go:546 Tracker.CollapsePipingFlowTransformations b224986204c116d3
    // CollapsePipingFlowTransformations replaces an inclusive range of adjacent
    // steps with one operator at the last step. Nested applications are rewritten
    // together so removing an input step cannot overlap the replacement edit.
    //
    // Rust: tsrs's visitor callback is a `'static` closure, so it captures what Go's closure reads from the flow
    // (each step's kind and input node) instead of the flow, and the factory instead of the tracker.
    pub fn collapse_piping_flow_transformations(
        &mut self,
        source_file: Option<P<SourceFile>>,
        flow: Option<&PipingFlow>,
        start: i64,
        end: i64,
        replacement: PipingFlowTransformationReplacement,
    ) -> bool {
        let (Some(source_file), Some(flow)) = (source_file, flow) else {
            return false;
        };
        if start < 0
            || end < start
            || end >= flow.transformations().len()
            || replacement.callee.is_none()
        {
            return false;
        }
        let mut steps: FxHashMap<P<Node>, i64> = FxHashMap::default();
        let mut emptied_pipes: FxHashMap<P<Node>, TransformationKind> = FxHashMap::default();
        for i in start..=end {
            let Some(node) = piping_flow_transformation_node(flow.transformations().at(i)) else {
                return false;
            };
            steps.insert(node, i);
            let kind = flow.transformations().at(i).kind();
            if i < end && (kind == TransformationKind::Pipe || kind == TransformationKind::Pipeable)
            {
                let (call, _, _) = containing_call_argument(Some(node));
                // Rust: Go stores a nil key too, which no visited node matches.
                if let Some(call) = call {
                    emptied_pipes.insert(call, kind);
                }
            }
        }
        // Find the smallest source subtree containing all edited steps. Pipe
        // arguments require their containing call so they can be removed as a list.
        let mut target = piping_flow_transformation_node(flow.transformations().at(end));
        for i in start..=end {
            let mut node = piping_flow_transformation_node(flow.transformations().at(i));
            if is_piping_flow_argument(flow.transformations().at(i).kind()) {
                let (call, _, _) = containing_call_argument(node);
                node = call;
            }
            let Some(node) = node else {
                return false;
            };
            while let Some(t) = target {
                if node_within(Some(node), t) {
                    break;
                }
                target = t.parent();
            }
        }
        let Some(target) = target else {
            return false;
        };
        let kinds: Vec<TransformationKind> =
            flow.transformations().all().map(|(_, step)| step.kind()).collect();
        // Rust: Go calls `flow.TransformationInputNode(index)` in the visitor; it only reads the flow, so each
        // step's input is read up front.
        let inputs: Vec<Option<P<Node>>> = (0..kinds.len() as i64)
            .map(|index| PipingFlow::transformation_input_node(Some(flow), index))
            .collect();
        // Rust: Go's closure assigns `replaced`; the `'static` visitor shares it through a cell.
        let replaced: Rc<Cell<Option<P<Node>>>> = Rc::new(Cell::new(None));
        let visit_replaced = Rc::clone(&replaced);
        let factory = self.tracker.node_factory.clone();
        let visit_factory = factory.clone();
        let visit = move |visitor: &mut NodeVisitor, node: P<Node>| -> Option<P<Node>> {
            let replaced = &visit_replaced;
            let f = &visit_factory;
            let Some(&index) = steps.get(&node) else {
                let updated = visitor.visit_each_child(Some(node)).unwrap();
                if let Some(&kind) = emptied_pipes.get(&node) {
                    let call = updated.as_call_expression();
                    if kind == TransformationKind::Pipeable && call.arguments().nodes().is_empty() {
                        return Some(
                            call.expression().as_property_access_expression().expression(),
                        );
                    }
                    if kind == TransformationKind::Pipe && call.arguments().nodes().len() == 1 {
                        return Some(call.arguments().nodes()[0]);
                    }
                }
                return Some(updated);
            };
            let step_kind = kinds[index as usize];
            if is_piping_flow_argument(step_kind) {
                if index < end {
                    return None;
                }
                replaced.set(Some(piping_flow_operator(f, replacement)));
                return replaced.get();
            }
            let Some(input) = inputs[index as usize] else {
                return Some(node);
            };
            let subject = visitor.visit_node(Some(input));
            if index < end {
                return subject;
            }
            // Rust: Go would build a list holding nil; the visited input of a kept step is never removed.
            let subject = subject.expect("the input of the collapsed step is kept");
            let mut arguments = clone_node_list_nodes(f, replacement.arguments);
            match step_kind {
                TransformationKind::DataFirst => arguments.insert(0, subject),
                TransformationKind::DataLast => arguments.push(subject),
                _ => {
                    replaced.set(Some(f.new_call_expression(
                        piping_flow_operator(f, replacement),
                        None,
                        None,
                        f.new_node_list(vec![subject]),
                        NodeFlags::None,
                    )));
                    return replaced.get();
                }
            }
            replaced.set(Some(f.new_call_expression(
                replacement.callee.unwrap(),
                None,
                replacement.type_arguments,
                f.new_node_list(arguments),
                NodeFlags::None,
            )));
            replaced.get()
        };
        let mut visitor =
            ast::new_node_visitor(Some(Rc::new(visit)), Some(factory), NodeVisitorHooks::default());
        let visited =
            visitor.visit_node(Some(target)).expect("the collapse target contains a kept step");
        let result = self.tracker.node_factory.deep_clone_node(Some(visited)).unwrap();
        let mut removed = Vec::with_capacity((end - start + 1) as usize);
        for i in start..=end {
            removed.push(piping_flow_transformation_node(flow.transformations().at(i)));
        }
        let result = self.retain_piping_flow_comments(
            source_file,
            target,
            visited,
            result,
            &removed,
            PipingFlow::transformation_input_node(Some(flow), start),
            replaced.get(),
        );
        ast::set_parent_in_children(result);
        self.replace_node(source_file, Some(target), Some(result), None);
        true
    }

    // go: internal/rewriter/piping_flow.go:649 Tracker.PipePipingFlowTransformations ceb9f8b60974e739
    // PipePipingFlowTransformations replaces target, the expression that
    // evaluates the flow's subject and its first count steps, with the input of
    // step start piped through the steps start to end-1, as in
    // input.pipe(f, g(a)), and applied to the steps end to count-1 as calls.
    // Comments in target stay with the subject, callee or argument they are
    // written in or before; a comment elsewhere in a step trails that step's
    // operator. It edits nothing and returns false when step start has no input
    // node.
    //
    // Rust: Go's nil receiver check has no counterpart (`&mut self`). `clones` keeps its keys in pairing order in
    // `order` for the owner search, as in `retain_piping_flow_comments`.
    pub fn pipe_piping_flow_transformations(
        &mut self,
        source_file: Option<P<SourceFile>>,
        target: Option<P<Node>>,
        flow: Option<&PipingFlow>,
        start: i64,
        end: i64,
        count: i64,
    ) -> bool {
        let (Some(source_file), Some(target), Some(flow)) = (source_file, target, flow) else {
            return false;
        };
        if start < 0 || end < start || count < end || count > flow.transformations().len() {
            return false;
        }
        let Some(input) = PipingFlow::transformation_input_node(Some(flow), start) else {
            return false;
        };
        let f = self.tracker.node_factory.clone();
        // Each kept source node is cloned on its own, so the clone of every
        // comment owner is known.
        let mut clones: FxHashMap<P<Node>, P<Node>> = FxHashMap::default();
        let mut order: Vec<P<Node>> = Vec::new();
        let mut kept: Vec<P<Node>> = Vec::new();
        let mut clone = |node: P<Node>| -> P<Node> {
            let cloned = f.deep_clone_node(Some(node)).unwrap();
            kept.push(node);
            pair_piping_flow_clones(node, cloned, &mut |original, clone| {
                if original.pos().source_offset().is_some() {
                    clones.insert(original, clone);
                    order.push(original);
                }
            });
            cloned
        };
        // Rust: Go's `cloneArgs` closure would borrow `clone` while it is borrowed mutably, so it is a local
        // function taking `clone`.
        fn clone_args(
            step: &PipingFlowTransformation,
            clone: &mut impl FnMut(P<Node>) -> P<Node>,
        ) -> Vec<P<Node>> {
            let mut args = Vec::with_capacity(step.args().len() as usize);
            for (_, &a) in step.args().all() {
                args.push(clone(a));
            }
            args
        }
        // The source node of each step, and the operator built for it.
        let mut step_nodes: Vec<Option<P<Node>>> = Vec::new();
        let mut operators: Vec<P<Node>> = Vec::new();

        let subject = clone(input);
        let mut pipe_args = Vec::with_capacity((end - start) as usize);
        for i in start..end {
            let step = flow.transformations().at(i);
            let mut arg = clone(step.callee());
            if step.args().len() > 0 {
                let args = clone_args(step, &mut clone);
                arg =
                    f.new_call_expression(arg, None, None, f.new_node_list(args), NodeFlags::None);
            }
            step_nodes.push(piping_flow_transformation_node(step));
            operators.push(arg);
            pipe_args.push(arg);
        }
        let piped = pipe_args.len();
        let pipe_access = f.new_property_access_expression(
            subject,
            None,
            f.new_identifier("pipe"),
            NodeFlags::None,
        );
        let mut result = f.new_call_expression(
            pipe_access,
            None,
            None,
            f.new_node_list(pipe_args),
            NodeFlags::None,
        );
        for i in end..count {
            let step = flow.transformations().at(i);
            if step.kind() == TransformationKind::EffectFn
                || step.kind() == TransformationKind::EffectFnUntraced
            {
                continue;
            }
            let callee = clone(step.callee());
            if step.kind() == TransformationKind::Call {
                result = f.new_call_expression(
                    callee,
                    None,
                    None,
                    f.new_node_list(vec![result]),
                    NodeFlags::None,
                );
            } else if step.kind() == TransformationKind::CallWithOptionals {
                let mut args = vec![result];
                args.extend(clone_args(step, &mut clone));
                result = f.new_call_expression(
                    callee,
                    None,
                    None,
                    f.new_node_list(args),
                    NodeFlags::None,
                );
            } else if step.args().len() > 0 {
                // Curried form: callee(args...)(result)
                let args = clone_args(step, &mut clone);
                let curried = f.new_call_expression(
                    callee,
                    None,
                    None,
                    f.new_node_list(args),
                    NodeFlags::None,
                );
                result = f.new_call_expression(
                    curried,
                    None,
                    None,
                    f.new_node_list(vec![result]),
                    NodeFlags::None,
                );
            } else {
                result = f.new_call_expression(
                    callee,
                    None,
                    None,
                    f.new_node_list(vec![result]),
                    NodeFlags::None,
                );
            }
            step_nodes.push(piping_flow_transformation_node(step));
            operators.push(result);
        }

        let result = self.retain_piped_flow_comments(
            source_file,
            target,
            result,
            &clones,
            &order,
            &kept,
            &step_nodes,
            &operators,
            piped,
        );
        ast::set_parent_in_children(result);
        self.replace_node(source_file, Some(target), Some(result), None);
        true
    }

    // go: internal/rewriter/piping_flow.go:727 Tracker.retainPipedFlowComments bfa2624b9f55f197
    // retainPipedFlowComments re-attaches the comments of target to result, built
    // by PipePipingFlowTransformations from the kept nodes, whose clones are in
    // clones, and from the steps, whose source nodes are stepNodes and whose
    // built operators are operators, the first piped of them piped.
    //
    // Rust: `order` lists the keys of `clones` in pairing order, and the function returns `result`, rebuilt when
    // a comment went into a block (see `retain_piping_flow_comments`).
    #[expect(clippy::too_many_arguments, reason = "mirrors Go's signature")]
    pub(crate) fn retain_piped_flow_comments(
        &self,
        source_file: P<SourceFile>,
        target: P<Node>,
        result: P<Node>,
        clones: &FxHashMap<P<Node>, P<Node>>,
        order: &[P<Node>],
        kept: &[P<Node>],
        step_nodes: &[Option<P<Node>>],
        operators: &[P<Node>],
        piped: usize,
    ) -> P<Node> {
        let comments = source_comments(
            source_file,
            scanner::get_token_pos_of_node(target, source_file, false),
            target.end().expect_source(PARSED_NODE),
        );
        let text = source_file.text();
        let end = |node: P<Node>| node.end().expect_source(PARSED_NODE);
        // innermost returns the index of the shortest of nodes whose range, from
        // its position to end(node), contains comment, or -1.
        //
        // Rust: `None` stands for -1.
        let innermost = |comment: &CommentRange,
                         nodes: &mut dyn Iterator<Item = Option<P<Node>>>,
                         node_end: &dyn Fn(P<Node>) -> u32|
         -> Option<usize> {
            let mut found: Option<(usize, u32)> = None;
            for (i, node) in nodes.enumerate() {
                let Some(node) = node else { continue };
                let Some(pos) = node.pos().source_offset() else { continue };
                if comment.pos() >= pos
                    && comment.end() <= node_end(node)
                    && found.is_none_or(|(_, size)| end(node) - pos < size)
                {
                    found = Some((i, end(node) - pos));
                }
            }
            found.map(|(i, _)| i)
        };
        let mut blocks: FxHashMap<P<Node>, Vec<P<Node>>> = FxHashMap::default();
        for comment in &comments {
            // A comment within a kept node keeps its place there; one in a kept
            // node's leading trivia leads its clone.
            if let Some(owner) = piping_flow_comment_owner(source_file, comment, order) {
                self.place_piping_flow_comment(
                    source_file,
                    comment,
                    owner,
                    result,
                    clones,
                    &mut blocks,
                );
                continue;
            }
            if let Some(i) = innermost(comment, &mut kept.iter().map(|&node| Some(node)), &end) {
                self.add_piping_flow_comment(text, clones[&kept[i]], comment, true);
                continue;
            }
            // What is left of a step is its punctuation, so the comment follows
            // the step's operator: it leads the next piped operator, which keeps a
            // line comment off the comma, or else trails the operator itself.
            if let Some(i) = innermost(comment, &mut step_nodes.iter().copied(), &|node| {
                scanner::skip_trivia(text, end(node))
            }) {
                if i + 1 < piped {
                    self.add_piping_flow_comment(text, operators[i + 1], comment, true);
                } else {
                    self.add_piping_flow_comment(text, operators[i], comment, false);
                }
                continue;
            }
            self.add_piping_flow_comment(text, result, comment, true);
        }
        self.add_block_placeholders(result, blocks)
    }

    // go: internal/rewriter/piping_flow.go:773 Tracker.retainPipingFlowComments d2af828e0fc62995
    // retainPipingFlowComments re-attaches source comments to the synthesized
    // clone of a collapsed flow. Comments inside the removed steps move to the
    // replacement; every other comment stays with the innermost kept node that
    // contains it. Comments outside target stay in the source text, which the
    // replacement leaves untouched.
    //
    // Rust: tsrs's `Block` statements cannot be reassigned, so the placeholders Go appends to a block clone are
    // collected and the clone is rebuilt with them after every comment is attached (`add_block_placeholders`);
    // the function returns the possibly rebuilt `result`. `order` keeps the keys of `clones` in pairing
    // (pre-order) order for the owner search (see `piping_flow_comment_owner`).
    #[expect(clippy::too_many_arguments, reason = "mirrors Go's signature")]
    pub(crate) fn retain_piping_flow_comments(
        &self,
        source_file: P<SourceFile>,
        target: P<Node>,
        visited: P<Node>,
        result: P<Node>,
        removed: &[Option<P<Node>>],
        kept: Option<P<Node>>,
        replaced: Option<P<Node>>,
    ) -> P<Node> {
        let comments = source_comments(
            source_file,
            scanner::get_token_pos_of_node(target, source_file, false),
            target.end().expect_source(PARSED_NODE),
        );
        if comments.is_empty() {
            return result;
        }
        // Nodes built for the replacement have no source position; updated and
        // untouched nodes keep theirs, so they own the comments within their range.
        let mut clones: FxHashMap<P<Node>, P<Node>> = FxHashMap::default();
        let mut order: Vec<P<Node>> = Vec::new();
        let mut replaced_clone = result;
        pair_piping_flow_clones(visited, result, &mut |original, clone| {
            if Some(original) == replaced {
                replaced_clone = clone;
            }
            if original.pos().source_offset().is_some() {
                clones.insert(original, clone);
                order.push(original);
            }
        });
        let text = source_file.text();
        let pos = |node: P<Node>| node.pos().source_offset();
        let end = |node: P<Node>| node.end().expect_source(PARSED_NODE);
        // The kept subject keeps its leading trivia, and a removed step takes its
        // text plus the trivia up to the next token.
        let in_kept = |comment: &CommentRange| {
            kept.is_some_and(|kept| {
                pos(kept).is_some_and(|p| comment.pos() >= p && comment.end() <= end(kept))
            })
        };
        let in_removed = |comment: &CommentRange| {
            removed.iter().any(|node| {
                node.is_some_and(|node| {
                    pos(node).is_some_and(|p| {
                        comment.pos() >= p && comment.end() <= scanner::skip_trivia(text, end(node))
                    })
                })
            })
        };
        let mut blocks: FxHashMap<P<Node>, Vec<P<Node>>> = FxHashMap::default();
        for comment in &comments {
            if !in_kept(comment) && in_removed(comment) {
                self.add_piping_flow_comment(text, replaced_clone, comment, true);
                continue;
            }
            let owner = piping_flow_comment_owner(source_file, comment, &order).unwrap_or(visited);
            self.place_piping_flow_comment(
                source_file,
                comment,
                owner,
                result,
                &clones,
                &mut blocks,
            );
        }
        self.add_block_placeholders(result, blocks)
    }

    // go: internal/rewriter/piping_flow.go:858 Tracker.placePipingFlowComment c985809dfcef1a00
    // placePipingFlowComment attaches comment, owned by owner, to the clone of the
    // nearest kept child of owner so the comment keeps its place; an owner without
    // kept children around the comment takes it itself, and an owner that is not
    // kept leaves it to result.
    //
    // Rust: a placeholder for a block clone goes into `blocks`, for `add_block_placeholders`.
    pub(crate) fn place_piping_flow_comment(
        &self,
        source_file: P<SourceFile>,
        comment: &CommentRange,
        owner: P<Node>,
        result: P<Node>,
        clones: &FxHashMap<P<Node>, P<Node>>,
        blocks: &mut FxHashMap<P<Node>, Vec<P<Node>>>,
    ) {
        let text = source_file.text();
        let end = |node: P<Node>| node.end().expect_source(PARSED_NODE);
        let mut before: Option<P<Node>> = None;
        let mut after: Option<P<Node>> = None;
        for child in piping_flow_children(owner) {
            if !clones.contains_key(&child) {
                continue;
            }
            if end(child) <= comment.pos() {
                before = Some(child);
            } else if after.is_none()
                && scanner::get_token_pos_of_node(child, source_file, false) >= comment.end()
            {
                after = Some(child);
            }
        }
        if let Some(after) = after {
            self.add_piping_flow_comment(text, clones[&after], comment, true);
        } else if let Some(before) = before {
            self.add_piping_flow_comment(text, clones[&before], comment, false);
        } else if let Some(&owner_clone) = clones.get(&owner) {
            if owner_clone.kind() == Kind::Block {
                // Function bodies skip the comments of their block node, so keep
                // the comment inside the braces on a placeholder statement.
                let placeholder = self.tracker.node_factory.new_not_emitted_statement();
                self.add_piping_flow_comment(text, placeholder, comment, true);
                blocks.entry(owner_clone).or_default().push(placeholder);
            } else {
                self.add_piping_flow_comment(text, owner_clone, comment, true);
            }
        } else {
            self.add_piping_flow_comment(text, result, comment, true);
        }
    }

    /// Rust-only: rebuilds each block clone in `result` with the placeholder statements
    /// `place_piping_flow_comment` collected for it (Go appends them to the block directly);
    /// `update_block` copies the clone's emit node, and so its comments, to the rebuilt node.
    pub(crate) fn add_block_placeholders(
        &self,
        result: P<Node>,
        blocks: FxHashMap<P<Node>, Vec<P<Node>>>,
    ) -> P<Node> {
        if blocks.is_empty() {
            return result;
        }
        let factory = self.tracker.node_factory.clone();
        let visit_factory = factory.clone();
        let visit = move |visitor: &mut NodeVisitor, node: P<Node>| -> Option<P<Node>> {
            let updated = visitor.visit_each_child(Some(node)).unwrap();
            let Some(placeholders) = blocks.get(&node) else {
                return Some(updated);
            };
            let block = updated.as_block();
            let mut statements = block.statements().nodes().to_vec();
            statements.extend_from_slice(placeholders);
            Some(visit_factory.update_block(
                updated,
                visit_factory.new_node_list(statements),
                block.multi_line(),
            ))
        };
        let mut visitor =
            ast::new_node_visitor(Some(Rc::new(visit)), Some(factory), NodeVisitorHooks::default());
        visitor.visit_node(Some(result)).unwrap()
    }

    // go: internal/rewriter/piping_flow.go:916 Tracker.addPipingFlowComment ae97aebb26b284aa
    pub(crate) fn add_piping_flow_comment(
        &self,
        text: &str,
        node: P<Node>,
        comment: &CommentRange,
        leading: bool,
    ) {
        let mut body = &text[comment.pos() as usize + 2..comment.end() as usize];
        // A line comment always needs its line break, or it would swallow the code after it.
        let mut new_line = true;
        if comment.kind == Kind::MultiLineCommentTrivia {
            body = body.strip_suffix("*/").unwrap_or(body);
            new_line = comment.has_trailing_new_line;
        }
        if leading {
            self.tracker.emit_context.add_synthetic_leading_comment(
                node,
                comment.kind,
                body,
                new_line,
            );
        } else {
            self.tracker.emit_context.add_synthetic_trailing_comment(
                node,
                comment.kind,
                body,
                new_line,
            );
        }
    }
}

// go: internal/rewriter/piping_flow.go:816 pairPipingFlowClones 435279f145d89f9c
// pairPipingFlowClones calls visit with each node of original and the node at
// the same place in clone, a deep clone of it.
pub(crate) fn pair_piping_flow_clones(
    original: P<Node>,
    clone: P<Node>,
    visit: &mut dyn FnMut(P<Node>, P<Node>),
) {
    visit(original, clone);
    let (originals, cloned) = (piping_flow_children(original), piping_flow_children(clone));
    if originals.len() == cloned.len() {
        for (&original, &clone) in originals.iter().zip(&cloned) {
            pair_piping_flow_clones(original, clone, visit);
        }
    }
}

// go: internal/rewriter/piping_flow.go:826 pipingFlowChildren 24e461bb65e12dd0
pub(crate) fn piping_flow_children(node: P<Node>) -> Vec<P<Node>> {
    let mut nodes = Vec::new();
    node.for_each_child(&mut |child| {
        nodes.push(child);
        false
    });
    nodes
}

// go: internal/rewriter/piping_flow.go:840 pipingFlowCommentOwner b5bde8abbcf1573f
// pipingFlowCommentOwner returns the innermost kept source node, a key of
// clones, that contains comment, or nil. A kept node owns the text from its
// first token on. Its leading trivia belongs before it in its parent: a
// comment there must not end up between the node's first token and the rest,
// as in "return // comment\n value".
//
// Rust: takes the keys of `clones` in pairing (pre-order) order. Go ranges over the map, so between kept nodes
// of the same extent (a statement and its expression) the choice follows the map order; the Rust takes the
// innermost one.
pub(crate) fn piping_flow_comment_owner(
    source_file: P<SourceFile>,
    comment: &CommentRange,
    order: &[P<Node>],
) -> Option<P<Node>> {
    let size =
        |node: P<Node>| node.end().expect_source(PARSED_NODE) - node.pos().source_offset().unwrap();
    let mut owner: Option<P<Node>> = None;
    for &original in order {
        if piping_flow_comment_inside(source_file, comment, original)
            && owner.is_none_or(|owner| size(original) <= size(owner))
        {
            owner = Some(original);
        }
    }
    owner
}

// go: internal/rewriter/piping_flow.go:850 pipingFlowCommentInside 264a8fc0174f42ce
pub(crate) fn piping_flow_comment_inside(
    source_file: P<SourceFile>,
    comment: &CommentRange,
    node: P<Node>,
) -> bool {
    node.pos().source_offset().is_some()
        && comment.pos() >= scanner::get_token_pos_of_node(node, source_file, false)
        && comment.end() <= node.end().expect_source(PARSED_NODE)
}

// go: internal/rewriter/piping_flow.go:893 sourceComments 0d63739be11bd7e6
// sourceComments lists the comments between start and end in source order.
// Tokens are skipped by their parsed extent, so comment-like text inside
// literals, templates and regular expressions is not reported.
pub(crate) fn source_comments(
    source_file: P<SourceFile>,
    start: u32,
    end: u32,
) -> Vec<CommentRange> {
    let text = source_file.text();
    let mut s = scanner::Scanner::new();
    s.set_skip_trivia(false);
    s.set_text(&text[..end as usize]);
    s.reset_pos(start);
    let mut comments = Vec::new();
    let mut token = s.scan();
    while token != Kind::EndOfFile {
        match token {
            Kind::SingleLineCommentTrivia | Kind::MultiLineCommentTrivia => {
                let rest = text[s.token_end() as usize..].trim_start_matches([' ', '\t']);
                let new_line = rest.starts_with('\n') || rest.starts_with('\r');
                comments.push(CommentRange {
                    text_range: TextRange::new(s.token_start(), s.token_end()),
                    kind: token,
                    has_trailing_new_line: new_line,
                });
            }
            Kind::WhitespaceTrivia | Kind::NewLineTrivia | Kind::ConflictMarkerTrivia => {}
            _ => {
                let original = astnav::get_token_at_position(source_file, s.token_start());
                if let Some(original_end) = original.end().source_offset()
                    && original_end > s.token_end()
                {
                    s.reset_pos(original_end.min(end));
                }
            }
        }
        token = s.scan();
    }
    comments
}

// go: internal/rewriter/piping_flow.go:931 isPipingFlowArgument e95d8061c1653ef2
pub(crate) fn is_piping_flow_argument(kind: TransformationKind) -> bool {
    matches!(
        kind,
        TransformationKind::Pipe
            | TransformationKind::Pipeable
            | TransformationKind::EffectFn
            | TransformationKind::EffectFnUntraced
    )
}

// go: internal/rewriter/piping_flow.go:939 nodeWithin baedec3b3d887301
pub(crate) fn node_within(node: Option<P<Node>>, ancestor: P<Node>) -> bool {
    let mut node = node;
    while let Some(n) = node {
        if n == ancestor {
            return true;
        }
        node = n.parent();
    }
    false
}
