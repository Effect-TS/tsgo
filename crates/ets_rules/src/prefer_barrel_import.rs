use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_importstyle::{BarrelReader, Style};
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind, Node};
use ets_shim::diagnostics as tsdiag;
use ets_shim::scanner;

// go: internal/rules/prefer_barrel_import.go:12 PreferBarrelImport 64aa164f6a82c535
pub static PREFER_BARREL_IMPORT: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
        name: "preferBarrelImport",
        group: "style",
        description: "Reports imports and re-exports of individual modules from packages configured in barrelImportPackages that should go through the package barrel",
        default_severity: Severity::Off,
        supported_effect: vec!["v3", "v4"],
        codes: vec![
            tsdiag::X_0_IS_IMPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_NAMED_IMPORTS_FROM_THE_BARREL_1_USE_2_INSTEAD_EFFECT_PREFER_BARREL_IMPORT.code(),
            tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_NAMED_RE_EXPORTS_FROM_THE_BARREL_1_USE_2_INSTEAD_EFFECT_PREFER_BARREL_IMPORT.code(),
            tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_RE_EXPORTS_FROM_THE_BARREL_1_EFFECT_PREFER_BARREL_IMPORT.code(),
        ],
        replaced_by: vec![],
        run: run_prefer_barrel_import,
    }
});

// go: internal/rules/prefer_barrel_import.go:26 runPreferBarrelImport fb7fae17fd06d9d4
//
// Rust: `TypeParser::barrel_reader` is never nil (the compiler program always reads files), and the reader sits
// behind a lock (see there); Go's `ctx.Program.GetResolvedModuleFromModuleSpecifier` is the program's
// module-specifier host method of the same name.
pub(crate) fn run_prefer_barrel_import(ctx: &mut Context<'_, '_>) -> Vec<P<Diagnostic>> {
    let Some(options) = ctx.options else {
        return Vec::new();
    };
    if options.barrel_import_packages.is_empty() {
        return Vec::new();
    }
    let barrels = ctx.type_parser.barrel_reader();
    let policy = ets_importstyle::new_policy(ctx.options);

    let mut diags = Vec::new();
    for &stmt in ctx.source_file.statements().nodes() {
        let (Some(module_specifier), Some(bindings), type_only) = module_bindings(stmt) else {
            continue;
        };
        if bindings.kind() == Kind::NamedExports && bindings.elements().is_empty() {
            continue;
        }
        let specifier = module_specifier.text();
        if policy.style(specifier) != Style::Barrel {
            continue;
        }
        let Some(resolved) = ctx
            .program
            .as_module_specifier_generation_host()
            .get_resolved_module_from_module_specifier(ctx.source_file, module_specifier)
        else {
            continue;
        };
        let Some(barrel) =
            BarrelReader::find(Some(&mut *barrels.lock()), specifier, resolved.resolved_file_name)
        else {
            continue;
        };
        let location = ctx.get_error_range(module_specifier);
        if bindings.kind() == Kind::NamedExports || has_import_attributes(stmt) {
            // Re-exporting the namespace instead of its members would change the exported names, so there is no replacement
            diags.push(ctx.new_diagnostic(
                ctx.source_file,
                location,
                &tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_RE_EXPORTS_FROM_THE_BARREL_1_EFFECT_PREFER_BARREL_IMPORT,
                &[],
                &[specifier, &barrel.specifier],
            ));
            continue;
        }
        let mut binding = barrel.export_name.clone();
        if matches!(bindings.kind(), Kind::NamespaceImport | Kind::NamespaceExport) {
            let local_name = binding_name(bindings.name().unwrap());
            if local_name != barrel.export_name {
                binding = format!("{} as {}", barrel.export_name, local_name);
            }
        }
        let mut message = &tsdiag::X_0_IS_IMPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_NAMED_IMPORTS_FROM_THE_BARREL_1_USE_2_INSTEAD_EFFECT_PREFER_BARREL_IMPORT;
        let mut keyword = "import ".to_string();
        if stmt.kind() == Kind::ExportDeclaration {
            message = &tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_NAMED_RE_EXPORTS_FROM_THE_BARREL_1_USE_2_INSTEAD_EFFECT_PREFER_BARREL_IMPORT;
            keyword = "export ".to_string();
        }
        if type_only {
            keyword.push_str("type ");
        }
        diags.push(ctx.new_diagnostic(
            ctx.source_file,
            location,
            message,
            &[],
            &[
                specifier,
                &barrel.specifier,
                &format!("{keyword}{{ {binding} }} from \"{}\"", barrel.specifier),
            ],
        ));
    }
    diags
}

// go: internal/rules/prefer_barrel_import.go:102 moduleBindings ab98d00815d26b3e
// moduleBindings returns the module specifier and the bindings of an import
// declaration or a re-export, and whether the declaration is type-only.
// Bindings are nil for side-effect and default imports and for `export *`,
// which bind no name that the configured style could change.
pub(crate) fn module_bindings(stmt: P<Node>) -> (Option<P<Node>>, Option<P<Node>>, bool) {
    let mut module_specifier = None;
    let mut bindings = None;
    let mut type_only = false;
    match stmt.kind() {
        Kind::ImportDeclaration => {
            let import_decl = stmt.as_import_declaration();
            module_specifier = Some(import_decl.module_specifier);
            if let Some(import_clause) = import_decl.import_clause {
                bindings = import_clause.as_import_clause().named_bindings;
                type_only = import_clause.is_type_only();
            }
        }
        Kind::ExportDeclaration => {
            let export_decl = stmt.as_export_declaration();
            module_specifier = export_decl.module_specifier;
            bindings = export_decl.export_clause;
            type_only = export_decl.is_type_only;
        }
        _ => {}
    }
    if module_specifier.is_some_and(|m: P<Node>| m.kind() != Kind::StringLiteral) {
        module_specifier = None;
    }
    (module_specifier, bindings, type_only)
}

// go: internal/rules/prefer_barrel_import.go:124 bindingName 8c702c30a7d6df4f
// bindingName returns the name of a binding as it is written in an import or export, with the quotes of a string name.
pub(crate) fn binding_name(name: P<Node>) -> String {
    if name.kind() == Kind::StringLiteral {
        return scanner::get_text_of_node(name);
    }
    name.text().to_string()
}

// go: internal/rules/prefer_barrel_import.go:133 hasImportAttributes 428fd45db79f6066
// hasImportAttributes checks if a re-export has import attributes. They apply to
// its module specifier, so they can't be carried over to another module.
pub(crate) fn has_import_attributes(stmt: P<Node>) -> bool {
    stmt.kind() == Kind::ExportDeclaration && stmt.as_export_declaration().attributes.is_some()
}
