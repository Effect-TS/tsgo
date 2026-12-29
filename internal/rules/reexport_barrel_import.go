package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/importstyle"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

var ReexportBarrelImport = rule.Rule{
	Name:            "reexportBarrelImport",
	Group:           "style",
	Description:     "Reports re-exports of individual modules from packages configured in barrelImportPackages that should go through the package barrel",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_named_re_exports_from_the_barrel_1_Use_2_instead_effect_reexportBarrelImport.Code(),
		tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_re_exports_from_the_barrel_1_effect_reexportBarrelImport.Code(),
	},
	Run: runReexportBarrelImport,
}

func runReexportBarrelImport(ctx *rule.Context) []*ast.Diagnostic {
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
		if stmt.Kind != ast.KindExportDeclaration {
			continue
		}
		exportDecl := stmt.AsExportDeclaration()
		if exportDecl.ModuleSpecifier == nil || exportDecl.ModuleSpecifier.Kind != ast.KindStringLiteral {
			continue
		}
		// `export *` binds no name, so it has no barrel form
		exportClause := exportDecl.ExportClause
		if exportClause == nil || exportClause.Kind == ast.KindNamedExports && len(exportClause.Elements()) == 0 {
			continue
		}
		specifier := exportDecl.ModuleSpecifier.Text()
		if policy.Style(specifier) != importstyle.StyleBarrel {
			continue
		}
		resolved := ctx.Program.GetResolvedModuleFromModuleSpecifier(ctx.SourceFile, exportDecl.ModuleSpecifier)
		if resolved == nil {
			continue
		}
		barrel, ok := barrels.Find(specifier, resolved.ResolvedFileName)
		if !ok {
			continue
		}
		location := ctx.GetErrorRange(exportDecl.ModuleSpecifier)
		// Re-exporting the namespace instead of its members would change the exported names,
		// and import attributes can't be carried over to another module, so there is no replacement
		if exportClause.Kind == ast.KindNamedExports || exportDecl.Attributes != nil {
			diags = append(diags, ctx.NewDiagnostic(
				ctx.SourceFile,
				location,
				tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_re_exports_from_the_barrel_1_effect_reexportBarrelImport,
				nil,
				specifier,
				barrel.Specifier,
			))
			continue
		}
		binding := barrel.ExportName
		if exportedName := reexportedName(exportClause.Name()); exportedName != barrel.ExportName {
			binding = barrel.ExportName + " as " + exportedName
		}
		keyword := "export "
		if exportDecl.IsTypeOnly {
			keyword = "export type "
		}
		diags = append(diags, ctx.NewDiagnostic(
			ctx.SourceFile,
			location,
			tsdiag.X_0_is_re_exported_directly_but_barrelImportPackages_expects_named_re_exports_from_the_barrel_1_Use_2_instead_effect_reexportBarrelImport,
			nil,
			specifier,
			barrel.Specifier,
			keyword+"{ "+binding+" } from \""+barrel.Specifier+"\"",
		))
	}
	return diags
}

// reexportedName returns the exported name as it is written in a re-export, with the quotes of a string name.
func reexportedName(name *ast.Node) string {
	if name.Kind == ast.KindStringLiteral {
		return scanner.GetTextOfNode(name)
	}
	return name.Text()
}
