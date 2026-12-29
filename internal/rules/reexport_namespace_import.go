package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/importstyle"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
)

var ReexportNamespaceImport = rule.Rule{
	Name:            "reexportNamespaceImport",
	Group:           "style",
	Description:     "Reports named re-exports from packages configured in namespaceImportPackages that should be namespace re-exports",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_re_export_Use_2_instead_effect_reexportNamespaceImport.Code(),
		tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_namespace_re_exports_effect_reexportNamespaceImport.Code(),
	},
	Run: runReexportNamespaceImport,
}

func runReexportNamespaceImport(ctx *rule.Context) []*ast.Diagnostic {
	if ctx.Options == nil || len(ctx.Options.NamespaceImportPackages) == 0 {
		return nil
	}
	policy := importstyle.NewPolicy(ctx.Options)
	followReexports := ctx.Options.TopLevelNamedReexports == etscore.TopLevelNamedReexportsFollow

	var diags []*ast.Diagnostic
	for _, stmt := range ctx.SourceFile.Statements.Nodes {
		if stmt.Kind != ast.KindExportDeclaration {
			continue
		}
		exportDecl := stmt.AsExportDeclaration()
		if exportDecl.ModuleSpecifier == nil || exportDecl.ModuleSpecifier.Kind != ast.KindStringLiteral {
			continue
		}
		if exportDecl.ExportClause == nil || exportDecl.ExportClause.Kind != ast.KindNamedExports {
			continue
		}
		specifier := exportDecl.ModuleSpecifier.Text()
		if policy.Style(specifier) != importstyle.StyleNamespace {
			continue
		}

		moduleSymbol := ctx.TypeParser.GetSymbolAtLocation(exportDecl.ModuleSpecifier)
		if moduleSymbol != nil && ast.TSGetSymbolFlags(moduleSymbol)&ast.SymbolFlagsAlias != 0 {
			moduleSymbol = ctx.Checker.GetAliasedSymbol(moduleSymbol)
		}
		if moduleSymbol == nil {
			continue
		}
		moduleFile := symbolSourceFile(moduleSymbol)

		for _, element := range exportDecl.ExportClause.Elements() {
			sourceName := element.Name()
			if propertyName := element.PropertyName(); propertyName != nil {
				sourceName = propertyName
			}
			if sourceName.Kind != ast.KindIdentifier {
				continue
			}
			exportSymbol := ctx.Checker.TryGetMemberInModuleExports(sourceName.Text(), moduleSymbol)
			if exportSymbol == nil {
				continue
			}

			target, isReexport := namespaceImportTarget(ctx.Checker, exportSymbol, moduleFile, specifier, reexportedName(element.Name()))
			if isReexport && !followReexports {
				continue
			}
			location := ctx.GetErrorRange(element)
			// Only a namespace can be re-exported under the same name, and import
			// attributes can't be carried over to another module
			forwardedBy := namespaceExportDeclaration(exportSymbol)
			if target.specifier == "" || forwardedBy == nil || exportDecl.Attributes != nil || forwardedBy.Attributes != nil {
				diags = append(diags, ctx.NewDiagnostic(
					ctx.SourceFile,
					location,
					tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_namespace_re_exports_effect_reexportNamespaceImport,
					nil,
					sourceName.Text(),
					specifier,
				))
				continue
			}
			keyword := "export "
			if exportDecl.IsTypeOnly || element.IsTypeOnly() || forwardedBy.IsTypeOnly {
				keyword = "export type "
			}
			diags = append(diags, ctx.NewDiagnostic(
				ctx.SourceFile,
				location,
				tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_re_export_Use_2_instead_effect_reexportNamespaceImport,
				nil,
				sourceName.Text(),
				specifier,
				keyword+"* as "+target.name+" from \""+target.specifier+"\"",
			))
		}
	}
	return diags
}

// namespaceExportDeclaration returns the `export * as Name from` declaration of an export, or nil.
func namespaceExportDeclaration(exportSymbol *ast.Symbol) *ast.ExportDeclaration {
	declarations := ast.TSGetSymbolDeclarations(exportSymbol)
	if len(declarations) == 0 || declarations[0].Kind != ast.KindNamespaceExport {
		return nil
	}
	return declarations[0].Parent.AsExportDeclaration()
}
