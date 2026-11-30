use ets_shim::ast::{Kind, Node, SymbolFlags};
use ets_shim::checker::{Signature, SignatureKind, Type, TypeFlags};
use ets_shim::core::P;

use crate::vitest_api::reference_node_name;
use crate::*;

// go: internal/typeparser/pipeable.go:32 pipeAcceptsFunctionsKey ea3f3354751d41df
#[derive(Clone, Copy, PartialEq, Eq, Hash)]
pub(crate) struct PipeAcceptsFunctionsKey {
    t: P<Type>,
    count: i64,
}

impl TypeParser<'_> {
    // go: internal/typeparser/pipeable.go:13 TypeParser.IsPipeableType d8785ea2b6b414ec
    // IsPipeableType returns true if the type has a callable "pipe" property,
    // indicating it supports the pipeable pattern (e.g., value.pipe(f1, f2, ...)).
    pub fn is_pipeable_type(&mut self, t: impl Into<Option<P<Type>>>) -> bool {
        let Some(t) = t.into() else {
            return false;
        };
        cached(self, |l| &mut l.is_pipeable_type, t, |tp| !tp.pipe_call_signatures(t).is_empty())
    }

    // go: internal/typeparser/pipeable.go:24 TypeParser.pipeCallSignatures 3baadd21d6645e54
    // pipeCallSignatures returns the call signatures of the type's "pipe"
    // property, or nil when it has no "pipe" property.
    pub(crate) fn pipe_call_signatures(&mut self, t: P<Type>) -> &'static [P<Signature>] {
        let Some(pipe_type) = self.get_type_of_property_by_name(t, "pipe") else {
            return &[];
        };
        self.checker.get_signatures_of_type_exported(pipe_type, SignatureKind::Call)
    }

    // go: internal/typeparser/pipeable.go:43 TypeParser.PipeAcceptsFunctions e66040b4de9cc469
    // PipeAcceptsFunctions returns true if the type's "pipe" property has a call
    // signature that takes at least count arguments (a rest parameter takes any
    // number) and whose first count parameter types all have call signatures. A
    // type parameter is read through its constraint. Whether given functions are
    // assignable to those parameters is not checked. Node's Readable, whose pipe
    // takes a destination stream, is a callable "pipe" that does not qualify.
    //
    // Rust: tsrs' `get_type_at_position_exported` never returns nil, so only the constraint can be missing.
    pub fn pipe_accepts_functions(&mut self, t: impl Into<Option<P<Type>>>, count: i64) -> bool {
        let Some(t) = t.into() else {
            return false;
        };
        cached(
            self,
            |l| &mut l.pipe_accepts_functions,
            PipeAcceptsFunctionsKey { t, count },
            |tp| {
                let signatures = tp.pipe_call_signatures(t);
                let c = &mut *tp.checker;
                signatures.iter().any(|&signature| {
                    if !signature.has_rest_parameter()
                        && (signature.parameters().len() as i64) < count
                    {
                        return false;
                    }
                    for i in 0..count {
                        let mut parameter_type =
                            Some(c.get_type_at_position_exported(signature, i as usize));
                        if let Some(pt) = parameter_type
                            && pt.flags().intersects(TypeFlags::Instantiable)
                        {
                            parameter_type = c.get_base_constraint_of_type_exported(pt);
                        }
                        let Some(parameter_type) = parameter_type else {
                            return false;
                        };
                        if c.get_signatures_of_type_exported(parameter_type, SignatureKind::Call)
                            .is_empty()
                        {
                            return false;
                        }
                    }
                    true
                })
            },
        )
    }

    // go: internal/typeparser/pipeable.go:72 TypeParser.LiteralCannotBePipeable f40d4578c0d72fe2
    // An object literal's type has only its own properties plus those of the global
    // Object interface. An array literal's type is an array or tuple whose members
    // come from Array or ReadonlyArray and Object. The global interfaces are read
    // through their declared types so members inherited from augmented base
    // interfaces count.
    pub fn literal_cannot_be_pipeable(&mut self, node: impl Into<Option<P<Node>>>) -> bool {
        let Some(node) = node.into() else {
            return false;
        };
        let node = ets_shim::ast::skip_parentheses(node);
        match node.kind() {
            Kind::ObjectLiteralExpression => {
                for &member in node.as_object_literal_expression().properties().nodes() {
                    let name = member.name();
                    if member.kind() == Kind::SpreadAssignment {
                        return false;
                    }
                    let Some(name) = name else {
                        return false;
                    };
                    if name.kind() == Kind::ComputedPropertyName
                        || ets_shim::ast::get_text_of_property_name(name) == "pipe"
                    {
                        return false;
                    }
                }
                !self.global_interface_has_pipe("Object")
            }
            Kind::ArrayLiteralExpression => {
                !self.global_interface_has_pipe("Object")
                    && !self.global_interface_has_pipe("Array")
                    && !self.global_interface_has_pipe("ReadonlyArray")
            }
            _ => false,
        }
    }

    // go: internal/typeparser/pipeable.go:92 TypeParser.globalInterfaceHasPipe 70067f647ba61c91
    pub(crate) fn global_interface_has_pipe(&mut self, name: &str) -> bool {
        cached(
            self,
            |l| &mut l.global_interface_has_pipe,
            name.to_string(),
            |tp| {
                let Some(symbol) =
                    tp.checker.get_global_symbol_exported(name, SymbolFlags::Type, None)
                else {
                    return false;
                };
                let declared = tp.checker.get_declared_type_of_symbol_exported(symbol);
                tp.checker.get_property_of_type_exported(declared, "pipe").is_some()
            },
        )
    }

    // go: internal/typeparser/pipeable.go:107 TypeParser.IsSafelyPipeableCallee 87d1ec42b2b68018
    // IsSafelyPipeableCallee returns true if a callee expression can be safely
    // extracted into a pipe argument without losing `this` context.
    // This is used by the missedPipeableOpportunity rule to determine which
    // call expressions can be converted to pipe style.
    pub fn is_safely_pipeable_callee(&mut self, callee: impl Into<Option<P<Node>>>) -> bool {
        let Some(callee) = callee.into() else {
            return false;
        };

        // React hooks must be called directly: `atom.pipe(useAtomValue)` passes
        // the hook as a value, which the Rules of Hooks forbid. Only programs that
        // reference React can call hooks.
        if is_react_hook_name(reference_node_name(Some(callee))) && self.references_react() {
            return false;
        }

        // Call expressions are safe - they return a value
        if ets_shim::ast::is_call_expression(callee) {
            return true;
        }

        // Arrow functions are safe - no `this` binding
        if callee.kind() == Kind::ArrowFunction {
            return true;
        }

        // Function expressions are safe
        if callee.kind() == Kind::FunctionExpression {
            return true;
        }

        // Parenthesized expressions - check inner
        if callee.kind() == Kind::ParenthesizedExpression {
            return self
                .is_safely_pipeable_callee(callee.as_parenthesized_expression().expression());
        }

        // Simple identifiers - check if it's a module/namespace or standalone function
        if ets_shim::ast::is_identifier(callee) {
            let Some(sym) = self.get_symbol_at_location(callee) else {
                return false;
            };

            // Module/namespace imports are safe
            if sym
                .flags()
                .intersects(SymbolFlags::Module | SymbolFlags::Namespace | SymbolFlags::ValueModule)
            {
                return true;
            }

            // Check if the symbol's declaration is a function, variable, or import (not a method)
            if let Some(&decl) = sym.declarations().first() {
                match decl.kind() {
                    Kind::FunctionDeclaration
                    | Kind::VariableDeclaration
                    | Kind::ImportSpecifier
                    | Kind::ImportClause
                    | Kind::NamespaceImport => return true,
                    _ => {}
                }
            }

            return false;
        }

        // Property access - check if subject is a module/namespace
        if ets_shim::ast::is_property_access_expression(callee) {
            let prop_access = callee.as_property_access_expression();
            let subject = prop_access.expression();
            // Named imports such as `import { Effect } from "effect"` are aliases
            // of the module re-exported by the barrel.
            let sym = self.get_symbol_at_location(subject);
            let Some(sym) = self.resolve_aliased_symbol(sym) else {
                return false;
            };

            // Check if subject is a module/namespace
            if sym
                .flags()
                .intersects(SymbolFlags::Module | SymbolFlags::Namespace | SymbolFlags::ValueModule)
            {
                return true;
            }

            // Check if the symbol's declaration indicates it's a module import
            if let Some(&decl) = sym.declarations().first() {
                match decl.kind() {
                    Kind::NamespaceImport | Kind::SourceFile | Kind::ModuleDeclaration => {
                        return true;
                    }
                    _ => {}
                }
            }

            return false;
        }

        false
    }
}

// go: internal/typeparser/pipeable.go:204 isReactHookName 0516e0067bb3e6ac
// isReactHookName reports whether name follows the React hook naming
// convention used by eslint-plugin-react-hooks: `use` followed by an
// uppercase letter or a digit. The bare `use` is excluded, since Effect
// exports `Scope.use`, `Pool.use` and `Context.use`.
fn is_react_hook_name(name: &str) -> bool {
    let Some(rest) = name.strip_prefix("use") else {
        return false;
    };
    let Some(&first) = rest.as_bytes().first() else {
        return false;
    };
    first.is_ascii_uppercase() || first.is_ascii_digit()
}
