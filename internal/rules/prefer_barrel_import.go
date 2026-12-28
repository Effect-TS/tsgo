package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/importstyle"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

var PreferBarrelImport = rule.Rule{
	Name:            "preferBarrelImport",
	Group:           "style",
	Description:     "Reports imports and re-exports of individual modules from packages configured in barrelImportPackages that should go through the package barrel",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.X_0_is_imported_directly_but_barrelImportPackages_expects_named_imports_from_the_barrel_1_Use_2_instead_effect_preferBarrelImport.Code(),
		tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_named_re_exports_from_the_barrel_1_Use_2_instead_effect_preferBarrelImport.Code(),
		tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_re_exports_from_the_barrel_1_effect_preferBarrelImport.Code(),
	},
	Run: runPreferBarrelImport,
}

func runPreferBarrelImport(ctx *rule.Context) []*ast.Diagnostic {
	if ctx.Options == nil || len(ctx.Options.BarrelImportPackages) == 0 {
		return nil
	}
	barrels := ctx.TypeParser.BarrelReader()
	if barrels == nil {
		return nil
	}
	policy := importstyle.NewPolicy(ctx.Options)

	var diags []*ast.Diagnostic
	for _, stmt := range ctx.SourceFile.Statements.Nodes {
		moduleSpecifier, bindings, typeOnly := moduleBindings(stmt)
		if moduleSpecifier == nil || bindings == nil {
			continue
		}
		if bindings.Kind == ast.KindNamedExports && len(bindings.Elements()) == 0 {
			continue
		}
		specifier := moduleSpecifier.Text()
		if policy.Style(specifier) != importstyle.StyleBarrel {
			continue
		}
		resolved := ctx.Program.GetResolvedModuleFromModuleSpecifier(ctx.SourceFile, moduleSpecifier)
		if resolved == nil {
			continue
		}
		barrel, ok := barrels.Find(specifier, resolved.ResolvedFileName)
		if !ok {
			continue
		}
		location := ctx.GetErrorRange(moduleSpecifier)
		if bindings.Kind == ast.KindNamedExports || hasImportAttributes(stmt) {
			// Re-exporting the namespace instead of its members would change the exported names, so there is no replacement
			diags = append(diags, ctx.NewDiagnostic(
				ctx.SourceFile,
				location,
				tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_re_exports_from_the_barrel_1_effect_preferBarrelImport,
				nil,
				specifier,
				barrel.Specifier,
			))
			continue
		}
		binding := barrel.ExportName
		if bindings.Kind == ast.KindNamespaceImport || bindings.Kind == ast.KindNamespaceExport {
			if localName := bindingName(bindings.Name()); localName != barrel.ExportName {
				binding = barrel.ExportName + " as " + localName
			}
		}
		message := tsdiag.X_0_is_imported_directly_but_barrelImportPackages_expects_named_imports_from_the_barrel_1_Use_2_instead_effect_preferBarrelImport
		keyword := "import "
		if stmt.Kind == ast.KindExportDeclaration {
			message = tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_named_re_exports_from_the_barrel_1_Use_2_instead_effect_preferBarrelImport
			keyword = "export "
		}
		if typeOnly {
			keyword += "type "
		}
		diags = append(diags, ctx.NewDiagnostic(
			ctx.SourceFile,
			location,
			message,
			nil,
			specifier,
			barrel.Specifier,
			keyword+"{ "+binding+" } from \""+barrel.Specifier+"\"",
		))
	}
	return diags
}

// moduleBindings returns the module specifier and the bindings of an import
// declaration or a re-export, and whether the declaration is type-only.
// Bindings are nil for side-effect and default imports and for `export *`,
// which bind no name that the configured style could change.
func moduleBindings(stmt *ast.Node) (moduleSpecifier *ast.Node, bindings *ast.Node, typeOnly bool) {
	switch stmt.Kind {
	case ast.KindImportDeclaration:
		importDecl := stmt.AsImportDeclaration()
		moduleSpecifier = importDecl.ModuleSpecifier
		if importDecl.ImportClause != nil {
			bindings = importDecl.ImportClause.AsImportClause().NamedBindings
			typeOnly = importDecl.ImportClause.IsTypeOnly()
		}
	case ast.KindExportDeclaration:
		exportDecl := stmt.AsExportDeclaration()
		moduleSpecifier = exportDecl.ModuleSpecifier
		bindings = exportDecl.ExportClause
		typeOnly = exportDecl.IsTypeOnly
	}
	if moduleSpecifier != nil && moduleSpecifier.Kind != ast.KindStringLiteral {
		moduleSpecifier = nil
	}
	return moduleSpecifier, bindings, typeOnly
}

// bindingName returns the name of a binding as it is written in an import or export, with the quotes of a string name.
func bindingName(name *ast.Node) string {
	if name.Kind == ast.KindStringLiteral {
		return scanner.GetTextOfNode(name)
	}
	return name.Text()
}

// hasImportAttributes checks if a re-export has import attributes. They apply to
// its module specifier, so they can't be carried over to another module.
func hasImportAttributes(stmt *ast.Node) bool {
	return stmt.Kind == ast.KindExportDeclaration && stmt.AsExportDeclaration().Attributes != nil
}
