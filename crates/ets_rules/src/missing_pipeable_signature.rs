use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{
    self, Diagnostic, Kind, Node, OuterExpressionKinds, SourceFile, Symbol, SymbolFlags,
};
use ets_shim::checker::{Signature, SignatureKind, TypeFormatFlags};
use ets_shim::diagnostics as tsdiag;
use rustc_hash::FxHashSet;

// go: internal/rules/missing_pipeable_signature.go:12 MissingPipeableSignature 3a4da10e3aca0b7f
pub static MISSING_PIPEABLE_SIGNATURE: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
        name: "missingPipeableSignature",
        group: "style",
        description: "Reports exported fixed-arity functions whose call signatures have no corresponding pipeable overload",
        default_severity: Severity::Off,
        supported_effect: vec!["v3", "v4"],
        codes: vec![
            tsdiag::EXPORTED_FUNCTION_0_HAS_NO_PIPEABLE_OVERLOAD_CORRESPONDING_TO_ITS_SIGNATURE_1_EFFECT_MISSING_PIPEABLE_SIGNATURE.code(),
        ],
        replaced_by: vec![],
        run: check_missing_pipeable_signatures,
    }
});

// go: internal/rules/missing_pipeable_signature.go:24 checkMissingPipeableSignatures d8287eb8eec093cf
//
// Rust: Go's `map[*checker.Signature]bool` sets are `FxHashSet`s of the signature handles (pointer identity).
pub(crate) fn check_missing_pipeable_signatures(ctx: &mut Context<'_, '_>) -> Vec<P<Diagnostic>> {
    let source_file = ctx.source_file;
    let Some(module_symbol) =
        ets_typeparser::get_symbol_of_declaration(ctx.checker(), source_file.as_node())
    else {
        return Vec::new();
    };

    let mut diagnostics = Vec::new();
    for export_symbol in ctx.checker().get_exports_of_module_exported(module_symbol) {
        let (Some(target), Some(location)) = local_export_target(ctx, Some(export_symbol)) else {
            continue;
        };

        let Some(export_type) =
            ctx.checker().get_type_of_symbol_at_location(target, Some(location))
        else {
            continue;
        };
        let signatures = ctx.checker().get_signatures_of_type(export_type, SignatureKind::Call);
        if signatures.is_empty() {
            continue;
        }

        let mut pipeable_targets: FxHashSet<P<Signature>> = FxHashSet::default();
        let mut has_pipeable_signature: FxHashSet<P<Signature>> = FxHashSet::default();
        for &data_first in signatures {
            if !is_eligible_data_first_signature(Some(data_first)) {
                continue;
            }
            let params = data_first.parameters();
            for subject_index in [0, params.len() as i64 - 1] {
                for &candidate in signatures {
                    if candidate == data_first {
                        continue;
                    }
                    if ets_typeparser::matches_pipeable_signature(
                        ctx.type_parser,
                        Some(data_first),
                        Some(candidate),
                        subject_index,
                        None,
                    ) {
                        has_pipeable_signature.insert(data_first);
                        pipeable_targets.insert(candidate);
                    }
                }
            }
        }

        for &signature in signatures {
            if !is_eligible_data_first_signature(Some(signature))
                || pipeable_targets.contains(&signature)
                || has_pipeable_signature.contains(&signature)
            {
                continue;
            }
            if !is_signature_declared_in_source_file(signature, ctx.source_file)
                && !has_local_implementation_syntax(ctx, target)
            {
                continue;
            }
            let signature_text = ctx.checker().signature_to_string_ex(
                signature,
                Some(location),
                TypeFormatFlags::WriteArrowStyleSignature,
                None,
            );
            diagnostics.push(ctx.new_diagnostic(
                ctx.source_file,
                ctx.get_error_range(location),
                &tsdiag::EXPORTED_FUNCTION_0_HAS_NO_PIPEABLE_OVERLOAD_CORRESPONDING_TO_ITS_SIGNATURE_1_EFFECT_MISSING_PIPEABLE_SIGNATURE,
                &[],
                &[export_symbol.name(), &signature_text],
            ));
        }
    }

    diagnostics
}

// go: internal/rules/missing_pipeable_signature.go:85 localExportTarget 1c47a156a671c482
pub(crate) fn local_export_target(
    ctx: &mut Context<'_, '_>,
    export_symbol: Option<P<Symbol>>,
) -> (Option<P<Symbol>>, Option<P<Node>>) {
    let Some(export_symbol) = export_symbol else {
        return (None, None);
    };

    let mut target = export_symbol;
    if target.flags().intersects(SymbolFlags::Alias) {
        target = ctx.checker().get_aliased_symbol(target);
    }

    let mut target_declaration = None;
    for &declaration in target.declarations() {
        if ast::get_source_file_of_node(declaration) == Some(ctx.source_file) {
            target_declaration = Some(declaration);
            break;
        }
    }
    let Some(target_declaration) = target_declaration else {
        return (None, None);
    };

    let mut location = ast::get_name_of_declaration(target.value_declaration());
    if location.is_none() {
        location = ast::get_name_of_declaration(target_declaration);
    }
    if location.is_none() {
        location = Some(target_declaration);
    }
    (Some(target), location)
}

// go: internal/rules/missing_pipeable_signature.go:119 isEligibleDataFirstSignature 79131cc4f6ad805c
pub(crate) fn is_eligible_data_first_signature(signature: Option<P<Signature>>) -> bool {
    signature.is_some_and(|signature| {
        !signature.has_rest_parameter() && signature.parameters().len() >= 2
    })
}

// go: internal/rules/missing_pipeable_signature.go:126 isSignatureDeclaredInSourceFile 520c6d30c5645e2b
// isSignatureDeclaredInSourceFile reports whether sourceFile declares the call signature. A signature that another
// file declares (the result of a factory, a type imported for an annotation, a value assigned to a new export) is
// reported in the exporting file only when hasLocalImplementationSyntax holds for the export.
pub(crate) fn is_signature_declared_in_source_file(
    signature: P<Signature>,
    source_file: P<SourceFile>,
) -> bool {
    signature
        .declaration()
        .is_some_and(|declaration| ast::get_source_file_of_node(declaration) == Some(source_file))
}

// go: internal/rules/missing_pipeable_signature.go:136 hasLocalImplementationSyntax 13ec33129f857665
// hasLocalImplementationSyntax is a syntax test on the exported value. It reports whether the value is a variable or
// an inline default export of the source file whose expression is an arrow function, a function expression or a
// call of `dual`, with parentheses and type assertions skipped around the expression and around the callee. The
// rule treats these expressions as local implementations. It does not check where the body of a `dual` call comes
// from, and it does not look through another call, because that call can change the function it returns.
pub(crate) fn has_local_implementation_syntax(
    ctx: &mut Context<'_, '_>,
    target: P<Symbol>,
) -> bool {
    let Some(declaration) = target.value_declaration() else {
        return false;
    };
    if ast::get_source_file_of_node(declaration) != Some(ctx.source_file) {
        return false;
    }
    let expression = match declaration.kind() {
        Kind::VariableDeclaration => declaration.as_variable_declaration().initializer(),
        Kind::ExportAssignment => Some(declaration.as_export_assignment().expression()),
        _ => None,
    };
    let Some(expression) = expression else {
        return false;
    };
    let expression = ast::skip_outer_expressions(expression, OuterExpressionKinds::All);
    match expression.kind() {
        Kind::ArrowFunction | Kind::FunctionExpression => true,
        Kind::CallExpression => {
            let callee = ast::skip_outer_expressions(
                expression.as_call_expression().expression(),
                OuterExpressionKinds::All,
            );
            ctx.type_parser.is_node_reference_to_effect_function_module_api(callee, "dual")
        }
        _ => false,
    }
}
