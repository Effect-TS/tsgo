use std::cell::Cell;
use std::rc::Rc;

use ets_shim::ast::{Kind, Node, Symbol, SymbolFlags};
use ets_shim::checker::{
    Checker, InferenceFlags, InferencePriority, Signature, SignatureKind, Type, TypeMapper,
};
use ets_shim::core::P;
use rustc_hash::{FxHashMap, FxHashSet};

use crate::*;

// go: internal/typeparser/pipeable_signature_instance.go:22 pipeableSignatureInstantiatesToDataFirst 0cf7d6d5ff921a96
// pipeableSignatureInstantiatesToDataFirst reports whether some choice of the
// pipeable overload's type arguments turns it into the data-first overload with
// the subject moved out. Effect v4 writes many pipeable overloads over the
// containers (`(n: number) => <S extends Iterable<any>>(self: S) =>
// ReadonlyArray.With<S, ReadonlyArray.Infer<S>>`) and the data-first ones over
// the elements (`<A>(self: Iterable<A>, n: number) => Array<A>`), so their
// binders cannot be zipped.
//
// The checker's inference only proposes the type arguments, from the data-first
// parameter types. The proof is that every parameter and the result,
// instantiated with them, match the data-first ones under signatureTypeMatcher
// with no binder left to pair.
pub(crate) fn pipeable_signature_instantiates_to_data_first(
    tp: &mut TypeParser<'_>,
    data_first: P<Signature>,
    candidate: P<Signature>,
    subject_index: i64,
) -> bool {
    let (left_parameters, right_parameters) = (data_first.parameters(), candidate.parameters());
    if subject_index < 0
        || subject_index >= left_parameters.len() as i64
        || right_parameters.len() != left_parameters.len() - 1
        || data_first.has_rest_parameter()
        || candidate.has_rest_parameter()
        || tp.checker.get_type_predicate_of_signature(data_first).is_some()
    {
        return false;
    }
    let subject_index = subject_index as usize;
    let candidate_return = tp.checker.get_return_type_of_signature_exported(candidate);
    let returned_signatures =
        tp.checker.get_signatures_of_type_exported(candidate_return, SignatureKind::Call);
    if returned_signatures.len() != 1 || returned_signatures[0].target().is_some() {
        return false;
    }
    let returned = returned_signatures[0];
    if returned.parameters().len() != 1
        || returned.has_rest_parameter()
        || tp.checker.get_type_predicate_of_signature(returned).is_some()
    {
        return false;
    }
    // Types alone cannot tell the subject of a symmetric operation such as
    // Array.union from its argument, so the declared names have to.
    if !is_likely_self_parameter(Some(left_parameters[subject_index]))
        || !is_likely_self_parameter(Some(returned.parameters()[0]))
    {
        return false;
    }
    let binders = [candidate.type_parameters(), returned.type_parameters()].concat();
    // Inferring and instantiating is only worth it when the subject itself is a
    // constrained binder, the container the data-first overload spells out.
    let self_type = tp.checker.get_type_of_symbol_exported(returned.parameters()[0]);
    if !binders.contains(&self_type)
        || tp.checker.get_constraint_of_type_parameter_exported(self_type).is_none()
    {
        return false;
    }
    // The declared result may be a type that recurses forever once instantiated,
    // which the checker reports as an error of the user's program.
    if uses_recursive_type_alias(tp, candidate.declaration()) {
        return false;
    }

    let mut paired_parameters = right_parameters.to_vec();
    paired_parameters.insert(subject_index, returned.parameters()[0]);
    let context = Checker::new_inference_context(&binders, None, InferenceFlags::None, None);
    let inferences = context.inferences.get();
    for (i, &left) in left_parameters.iter().enumerate() {
        if symbol_is_optional(Some(left)) != symbol_is_optional(Some(paired_parameters[i])) {
            return false;
        }
        let source = tp.checker.get_type_of_symbol_exported(left);
        let target = tp.checker.get_type_of_symbol_exported(paired_parameters[i]);
        tp.checker.infer_types(
            inferences,
            source,
            target,
            InferencePriority::NONE,
            false, /*contravariant*/
        );
    }
    let mapper = Checker::get_mapper_from_context(Some(context));
    if !substitutes_container_binder(tp.checker, data_first.type_parameters(), &binders, mapper) {
        return false;
    }
    let mut m = SignatureTypeMatcher {
        left_to_right: FxHashMap::default(),
        right_to_left: FxHashMap::default(),
        left_binders: FxHashSet::default(),
        right_binders: FxHashSet::default(),
        active: FxHashSet::default(),
        work: Rc::new(Cell::new(0)),
        union_search: Rc::new(Cell::new(0)),
        self_dual: false,
        instantiated: true,
        extra_binder: None,
        extra_binder_target: None,
        extra_binder_matches_any: false,
    };
    for (i, &left) in left_parameters.iter().enumerate() {
        let left_type = tp.checker.get_type_of_symbol_exported(left);
        let right_type = tp.checker.get_type_of_symbol_exported(paired_parameters[i]);
        let right_type = tp.checker.instantiate_type(right_type, mapper);
        if !m.compare_type(tp, Some(left_type), Some(right_type), 0) {
            return false;
        }
    }
    let left_return = tp.checker.get_return_type_of_signature_exported(data_first);
    let right_return = tp.checker.get_return_type_of_signature_exported(returned);
    let right_return = tp.checker.instantiate_type(right_return, mapper);
    m.compare_type(tp, Some(left_return), Some(right_return), 0)
}

// go: internal/typeparser/pipeable_signature_instance.go:97 usesRecursiveTypeAlias 08d89f6957299d78
// usesRecursiveTypeAlias reports whether the types written in the signature
// declaration reach a type alias that refers back to itself. Only such an alias
// can make instantiating the signature endless: interfaces and classes resolve
// their members on demand. A declaration without a written return type counts as
// one, since its types cannot be read.
pub(crate) fn uses_recursive_type_alias(
    tp: &mut TypeParser<'_>,
    declaration: Option<P<Node>>,
) -> bool {
    fn visit(
        tp: &mut TypeParser<'_>,
        visiting: &mut FxHashMap<P<Symbol>, bool>,
        node: P<Node>,
    ) -> bool {
        if node.kind() != Kind::Identifier {
            return node.for_each_child(&mut |child| visit(tp, visiting, child));
        }
        let symbol = tp.get_symbol_at_location(node);
        let Some(symbol) = tp.resolve_aliased_symbol(symbol) else {
            return false;
        };
        if !symbol.flags().intersects(SymbolFlags::TypeAlias) {
            return false;
        }
        if let Some(&active) = visiting.get(&symbol) {
            return active;
        }
        visiting.insert(symbol, true);
        for &alias_declaration in symbol.declarations() {
            if alias_declaration.kind() == Kind::TypeAliasDeclaration
                && let Some(type_node) = alias_declaration.type_node()
                && visit(tp, visiting, type_node)
            {
                return true;
            }
        }
        visiting.insert(symbol, false);
        false
    }
    let Some(declaration) = declaration else {
        return true;
    };
    let Some(return_type) = declaration.type_node() else {
        return true;
    };
    // An alias maps to true while its own type is being visited.
    let mut visiting = FxHashMap::default();
    for &type_parameter in declaration.type_parameters() {
        if visit(tp, &mut visiting, type_parameter) {
            return true;
        }
    }
    for &parameter in declaration.parameters() {
        if let Some(type_node) = parameter.type_node()
            && visit(tp, &mut visiting, type_node)
        {
            return true;
        }
    }
    visit(tp, &mut visiting, return_type)
}

// go: internal/typeparser/pipeable_signature_instance.go:141 substitutesContainerBinder f8e7be8f1c7236a4
// substitutesContainerBinder reports whether mapper replaces at least one
// constrained binder with a type other than a data-first binder, without
// sending two binders to the same data-first binder. Overloads that differ only
// in how they name their binders belong to the exact comparison, which also
// checks constraints and defaults, and its answer stands.
pub(crate) fn substitutes_container_binder(
    c: &mut Checker,
    data_first_binders: &[P<Type>],
    binders: &[P<Type>],
    mapper: Option<P<TypeMapper>>,
) -> bool {
    let mut container = false;
    let mut renamed: FxHashSet<P<Type>> = FxHashSet::default();
    for &binder in binders {
        let target = c.instantiate_type(binder, mapper);
        let constraint = c.get_constraint_of_type_parameter_exported(binder);
        if let Some(constraint) = constraint
            && binders.contains(&constraint)
            && target == c.instantiate_type(constraint, mapper)
        {
            // Array.sort's `A extends B` is only mentioned by another binder's
            // constraint, so inference falls back to B.
            continue;
        }
        if !data_first_binders.contains(&target) {
            container = container || constraint.is_some();
            continue;
        }
        if !renamed.insert(target) {
            return false;
        }
    }
    container
}
