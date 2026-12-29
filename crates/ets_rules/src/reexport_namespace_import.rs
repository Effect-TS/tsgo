use std::sync::LazyLock;

use ets_etscore::{Severity, TopLevelNamedReexportsMode};
use ets_importstyle::Style;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind, Node, Symbol, SymbolFlags};
use ets_shim::diagnostics as tsdiag;

use crate::{namespace_import_target, reexported_name, symbol_source_file};

// go: internal/rules/reexport_namespace_import.go:11 ReexportNamespaceImport 96b921cbcd4b06f1
pub static REEXPORT_NAMESPACE_IMPORT: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
        name: "reexportNamespaceImport",
        group: "style",
        description: "Reports named re-exports from packages configured in namespaceImportPackages that should be namespace re-exports",
        default_severity: Severity::Off,
        supported_effect: vec!["v3", "v4"],
        codes: vec![
            tsdiag::X_0_IS_RE_EXPORTED_BY_NAME_FROM_1_BUT_NAMESPACE_IMPORT_PACKAGES_EXPECTS_A_NAMESPACE_RE_EXPORT_USE_2_INSTEAD_EFFECT_REEXPORT_NAMESPACE_IMPORT.code(),
            tsdiag::X_0_IS_RE_EXPORTED_BY_NAME_FROM_1_BUT_NAMESPACE_IMPORT_PACKAGES_EXPECTS_NAMESPACE_RE_EXPORTS_EFFECT_REEXPORT_NAMESPACE_IMPORT.code(),
        ],
        replaced_by: vec![],
        run: run_reexport_namespace_import,
    }
});

// go: internal/rules/reexport_namespace_import.go:24 runReexportNamespaceImport 5b8810ba1f9ab6ec
pub(crate) fn run_reexport_namespace_import(ctx: &mut Context<'_, '_>) -> Vec<P<Diagnostic>> {
    let Some(options) = ctx.options else {
        return Vec::new();
    };
    if options.namespace_import_packages.is_empty() {
        return Vec::new();
    }
    let policy = ets_importstyle::new_policy(ctx.options);
    let follow_reexports = options.top_level_named_reexports == TopLevelNamedReexportsMode::Follow;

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
        let Some(export_clause) = export_decl.export_clause else {
            continue;
        };
        if export_clause.kind() != Kind::NamedExports {
            continue;
        }
        let specifier = module_specifier.text();
        if policy.style(specifier) != Style::Namespace {
            continue;
        }

        let mut module_symbol = ctx.type_parser.get_symbol_at_location(module_specifier);
        if let Some(symbol) = module_symbol
            && symbol.flags().intersects(SymbolFlags::Alias)
        {
            module_symbol = Some(ctx.checker().get_aliased_symbol(symbol));
        }
        let Some(module_symbol) = module_symbol else {
            continue;
        };
        let module_file = symbol_source_file(module_symbol);

        for &element in export_clause.elements() {
            let mut source_name = element.name().unwrap();
            if let Some(property_name) = element.property_name() {
                source_name = property_name;
            }
            if source_name.kind() != Kind::Identifier {
                continue;
            }
            let Some(export_symbol) =
                ctx.checker().try_get_member_in_module_exports(source_name.text(), module_symbol)
            else {
                continue;
            };

            let (target, is_reexport) = namespace_import_target(
                ctx.checker(),
                export_symbol,
                module_file,
                specifier,
                &reexported_name(element.name().unwrap()),
            );
            if is_reexport && !follow_reexports {
                continue;
            }
            let location = ctx.get_error_range(element);
            // Only a namespace can be re-exported under the same name, and import
            // attributes can't be carried over to another module
            let forwarded_by = namespace_export_declaration(export_symbol).filter(|d| {
                !target.specifier.is_empty()
                    && export_decl.attributes.is_none()
                    && d.as_export_declaration().attributes.is_none()
            });
            let Some(forwarded_by) = forwarded_by else {
                diags.push(ctx.new_diagnostic(
                    ctx.source_file,
                    location,
                    &tsdiag::X_0_IS_RE_EXPORTED_BY_NAME_FROM_1_BUT_NAMESPACE_IMPORT_PACKAGES_EXPECTS_NAMESPACE_RE_EXPORTS_EFFECT_REEXPORT_NAMESPACE_IMPORT,
                    &[],
                    &[source_name.text(), specifier],
                ));
                continue;
            };
            let mut keyword = "export ";
            if export_decl.is_type_only
                || element.is_type_only()
                || forwarded_by.as_export_declaration().is_type_only
            {
                keyword = "export type ";
            }
            diags.push(ctx.new_diagnostic(
                ctx.source_file,
                location,
                &tsdiag::X_0_IS_RE_EXPORTED_BY_NAME_FROM_1_BUT_NAMESPACE_IMPORT_PACKAGES_EXPECTS_A_NAMESPACE_RE_EXPORT_USE_2_INSTEAD_EFFECT_REEXPORT_NAMESPACE_IMPORT,
                &[],
                &[
                    source_name.text(),
                    specifier,
                    &format!("{keyword}* as {} from \"{}\"", target.name, target.specifier),
                ],
            ));
        }
    }
    diags
}

// go: internal/rules/reexport_namespace_import.go:108 namespaceExportDeclaration d5ef2e6c6ccf4be3
// namespaceExportDeclaration returns the `export * as Name from` declaration of an export, or nil.
pub(crate) fn namespace_export_declaration(export_symbol: P<Symbol>) -> Option<P<Node>> {
    let &declaration = export_symbol.declarations().first()?;
    if declaration.kind() != Kind::NamespaceExport {
        return None;
    }
    declaration.parent()
}
