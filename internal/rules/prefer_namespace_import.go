package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/importstyle"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
)

var PreferNamespaceImport = rule.Rule{
	Name:            "preferNamespaceImport",
	Group:           "style",
	Description:     "Reports named imports and re-exports from packages configured in namespaceImportPackages that should be namespace imports and re-exports",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.X_0_is_imported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_import_Use_2_instead_effect_preferNamespaceImport.Code(),
		tsdiag.X_0_is_imported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_import_of_the_module_that_declares_0_effect_preferNamespaceImport.Code(),
		tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_re_export_Use_2_instead_effect_preferNamespaceImport.Code(),
		tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_namespace_re_exports_effect_preferNamespaceImport.Code(),
	},
	Run: runPreferNamespaceImport,
}

func runPreferNamespaceImport(ctx *rule.Context) []*ast.Diagnostic {
	if ctx.Options == nil || len(ctx.Options.NamespaceImportPackages) == 0 {
		return nil
	}
	policy := importstyle.NewPolicy(ctx.Options)
	followReexports := ctx.Options.TopLevelNamedReexports == etscore.TopLevelNamedReexportsFollow

	var diags []*ast.Diagnostic
	for _, stmt := range ctx.SourceFile.Statements.Nodes {
		moduleSpecifier, bindings, declarationTypeOnly := moduleBindings(stmt)
		if moduleSpecifier == nil || bindings == nil || bindings.Kind != ast.KindNamedImports && bindings.Kind != ast.KindNamedExports {
			continue
		}
		specifier := moduleSpecifier.Text()
		if policy.Style(specifier) != importstyle.StyleNamespace {
			continue
		}

		moduleSymbol := ctx.TypeParser.GetSymbolAtLocation(moduleSpecifier)
		if moduleSymbol != nil && ast.TSGetSymbolFlags(moduleSymbol)&ast.SymbolFlagsAlias != 0 {
			moduleSymbol = ctx.Checker.GetAliasedSymbol(moduleSymbol)
		}
		if moduleSymbol == nil {
			continue
		}
		moduleFile := symbolSourceFile(moduleSymbol)

		for _, element := range bindings.Elements() {
			importedName := element.Name()
			if propertyName := element.PropertyName(); propertyName != nil {
				importedName = propertyName
			}
			if importedName.Kind != ast.KindIdentifier {
				continue
			}
			exportSymbol := ctx.Checker.TryGetMemberInModuleExports(importedName.Text(), moduleSymbol)
			if exportSymbol == nil {
				continue
			}

			target, isReexport := namespaceImportTarget(ctx.Checker, exportSymbol, moduleFile, specifier, bindingName(element.Name()))
			if isReexport && !followReexports {
				continue
			}
			typeOnly := declarationTypeOnly || element.IsTypeOnly()
			location := ctx.GetErrorRange(element)
			if element.Kind == ast.KindExportSpecifier {
				// Only a namespace can be re-exported under the same name
				forwardedBy := namespaceExportDeclaration(exportSymbol)
				if target.specifier == "" || forwardedBy == nil || hasImportAttributes(stmt) || hasImportAttributes(forwardedBy) {
					diags = append(diags, ctx.NewDiagnostic(
						ctx.SourceFile,
						location,
						tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_namespace_re_exports_effect_preferNamespaceImport,
						nil,
						importedName.Text(),
						specifier,
					))
					continue
				}
				diags = append(diags, ctx.NewDiagnostic(
					ctx.SourceFile,
					location,
					tsdiag.X_0_is_re_exported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_re_export_Use_2_instead_effect_preferNamespaceImport,
					nil,
					importedName.Text(),
					specifier,
					namespaceText("export ", target, typeOnly || forwardedBy.IsTypeOnly()),
				))
				continue
			}
			if target.specifier == "" {
				diags = append(diags, ctx.NewDiagnostic(
					ctx.SourceFile,
					location,
					tsdiag.X_0_is_imported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_import_of_the_module_that_declares_0_effect_preferNamespaceImport,
					nil,
					importedName.Text(),
					specifier,
				))
				continue
			}
			diags = append(diags, ctx.NewDiagnostic(
				ctx.SourceFile,
				location,
				tsdiag.X_0_is_imported_by_name_from_1_but_namespaceImportPackages_expects_a_namespace_import_Use_2_instead_effect_preferNamespaceImport,
				nil,
				importedName.Text(),
				specifier,
				namespaceText("import ", target, typeOnly),
			))
		}
	}
	return diags
}

// namespaceImport is the namespace import an offending named import should become.
// An empty specifier means the declaring module could not be derived.
type namespaceImport struct {
	name      string
	specifier string
}

// namespaceImportTarget classifies an export of the module at specifier.
// isReexport is true for exports that the module forwards from another module
// by name or through `export *`; those follow topLevelNamedReexports.
func namespaceImportTarget(c *checker.Checker, exportSymbol *ast.Symbol, moduleFile *ast.SourceFile, specifier string, localName string) (namespaceImport, bool) {
	declarations := ast.TSGetSymbolDeclarations(exportSymbol)
	if ast.TSGetSymbolFlags(exportSymbol)&ast.SymbolFlagsAlias == 0 {
		for _, declaration := range declarations {
			if ast.GetSourceFileOfNode(declaration) == moduleFile {
				return namespaceImport{name: importstyle.NamespaceName(specifier), specifier: specifier}, false
			}
		}
		return namespaceImport{}, true
	}

	if len(declarations) == 0 || ast.GetSourceFileOfNode(declarations[0]) != moduleFile {
		return namespaceImport{}, true
	}
	declaration := declarations[0]
	switch declaration.Kind {
	case ast.KindNamespaceExport:
		target := reexportTarget(declaration.Parent, specifier)
		return namespaceImport{name: localName, specifier: target}, false
	case ast.KindExportSpecifier:
		if exportDeclaration := declaration.Parent.Parent; exportDeclaration.AsExportDeclaration().ModuleSpecifier != nil {
			target := reexportTarget(exportDeclaration, specifier)
			return namespaceImport{name: importstyle.NamespaceName(target), specifier: target}, true
		}
	}
	// `export { local }` and `export default local` alias a declaration that
	// may live in the module itself.
	if aliased := c.GetImmediateAliasedSymbol(exportSymbol); aliased != nil && ast.TSGetSymbolFlags(aliased)&ast.SymbolFlagsAlias == 0 {
		return namespaceImportTarget(c, aliased, moduleFile, specifier, localName)
	}
	return namespaceImport{}, true
}

// reexportTarget derives the public specifier of the module an export
// declaration in the barrel at specifier forwards from.
func reexportTarget(exportDeclaration *ast.Node, specifier string) string {
	if exportDeclaration == nil || exportDeclaration.Kind != ast.KindExportDeclaration || !importstyle.IsBarrelFile(ast.GetSourceFileOfNode(exportDeclaration).FileName()) {
		return ""
	}
	moduleSpecifier := exportDeclaration.AsExportDeclaration().ModuleSpecifier
	if moduleSpecifier == nil || moduleSpecifier.Kind != ast.KindStringLiteral {
		return ""
	}
	return importstyle.ReexportSpecifier(specifier, moduleSpecifier.Text())
}

func symbolSourceFile(symbol *ast.Symbol) *ast.SourceFile {
	for _, declaration := range ast.TSGetSymbolDeclarations(symbol) {
		if declaration.Kind == ast.KindSourceFile {
			return declaration.AsSourceFile()
		}
	}
	if declaration := ast.TSGetSymbolValueDeclaration(symbol); declaration != nil {
		return ast.GetSourceFileOfNode(declaration)
	}
	return nil
}

func namespaceText(keyword string, target namespaceImport, typeOnly bool) string {
	if typeOnly {
		keyword += "type "
	}
	return keyword + "* as " + target.name + " from \"" + target.specifier + "\""
}

// namespaceExportDeclaration returns the `export * as Name from` declaration of an export, or nil.
func namespaceExportDeclaration(exportSymbol *ast.Symbol) *ast.Node {
	declarations := ast.TSGetSymbolDeclarations(exportSymbol)
	if len(declarations) == 0 || declarations[0].Kind != ast.KindNamespaceExport {
		return nil
	}
	return declarations[0].Parent
}
