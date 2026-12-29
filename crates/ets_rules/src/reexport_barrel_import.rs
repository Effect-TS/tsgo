use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_importstyle::{BarrelReader, Style};
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind, Node};
use ets_shim::diagnostics as tsdiag;
use ets_shim::scanner;

// go: internal/rules/reexport_barrel_import.go:12 ReexportBarrelImport bc0acdb8e709f93d
pub static REEXPORT_BARREL_IMPORT: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
        name: "reexportBarrelImport",
        group: "style",
        description: "Reports re-exports of individual modules from packages configured in barrelImportPackages that should go through the package barrel",
        default_severity: Severity::Off,
        supported_effect: vec!["v3", "v4"],
        codes: vec![
            tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_NAMED_RE_EXPORTS_FROM_THE_BARREL_1_USE_2_INSTEAD_EFFECT_REEXPORT_BARREL_IMPORT.code(),
            tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_RE_EXPORTS_FROM_THE_BARREL_1_EFFECT_REEXPORT_BARREL_IMPORT.code(),
        ],
        replaced_by: vec![],
        run: run_reexport_barrel_import,
    }
});

// go: internal/rules/reexport_barrel_import.go:25 runReexportBarrelImport a2091b928b04812d
//
// Rust: `TypeParser::barrel_reader` is never nil (the compiler program always reads files), and the reader sits
// behind a lock (see there); Go's `ctx.Program.GetResolvedModuleFromModuleSpecifier` is the program's
// module-specifier host method of the same name.
pub(crate) fn run_reexport_barrel_import(ctx: &mut Context<'_, '_>) -> Vec<P<Diagnostic>> {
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
        if stmt.kind() != Kind::ExportDeclaration {
            continue;
        }
        let export_decl = stmt.as_export_declaration();
        let Some(module_specifier) = export_decl.module_specifier else {
            continue;
        };
        if module_specifier.kind() != Kind::StringLiteral {
            continue;
        }
        // `export *` binds no name, so it has no barrel form
        let Some(export_clause) = export_decl.export_clause else {
            continue;
        };
        if export_clause.kind() == Kind::NamedExports && export_clause.elements().is_empty() {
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
        // Re-exporting the namespace instead of its members would change the exported names,
        // and import attributes can't be carried over to another module, so there is no replacement
        if export_clause.kind() == Kind::NamedExports || export_decl.attributes.is_some() {
            diags.push(ctx.new_diagnostic(
                ctx.source_file,
                location,
                &tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_RE_EXPORTS_FROM_THE_BARREL_1_EFFECT_REEXPORT_BARREL_IMPORT,
                &[],
                &[specifier, &barrel.specifier],
            ));
            continue;
        }
        let mut binding = barrel.export_name.clone();
        let exported_name = reexported_name(export_clause.name().unwrap());
        if exported_name != barrel.export_name {
            binding = format!("{} as {}", barrel.export_name, exported_name);
        }
        let mut keyword = "export ";
        if export_decl.is_type_only {
            keyword = "export type ";
        }
        diags.push(ctx.new_diagnostic(
            ctx.source_file,
            location,
            &tsdiag::X_0_IS_RE_EXPORTED_DIRECTLY_BUT_BARREL_IMPORT_PACKAGES_EXPECTS_NAMED_RE_EXPORTS_FROM_THE_BARREL_1_USE_2_INSTEAD_EFFECT_REEXPORT_BARREL_IMPORT,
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

// go: internal/rules/reexport_barrel_import.go:97 reexportedName eb185afe3e50fd43
// reexportedName returns the exported name as it is written in a re-export, with the quotes of a string name.
pub(crate) fn reexported_name(name: P<Node>) -> String {
    if name.kind() == Kind::StringLiteral {
        return scanner::get_text_of_node(name);
    }
    name.text().to_string()
}
