package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
)

var MissingPipeableSignature = rule.Rule{
	Name:            "missingPipeableSignature",
	Group:           "style",
	Description:     "Reports exported fixed-arity functions whose call signatures have no corresponding pipeable overload",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.Exported_function_0_has_no_pipeable_overload_corresponding_to_its_signature_1_effect_missingPipeableSignature.Code(),
	},
	Run: checkMissingPipeableSignatures,
}

func checkMissingPipeableSignatures(ctx *rule.Context) []*ast.Diagnostic {
	moduleSymbol := checker.Checker_getSymbolOfDeclaration(ctx.Checker, ctx.SourceFile.AsNode())
	if moduleSymbol == nil {
		return nil
	}

	var diagnostics []*ast.Diagnostic
	for _, exportSymbol := range ctx.Checker.GetExportsOfModule(moduleSymbol) {
		target, location := localExportTarget(ctx, exportSymbol)
		if target == nil || location == nil {
			continue
		}

		exportType := ctx.Checker.GetTypeOfSymbolAtLocation(target, location)
		if exportType == nil {
			continue
		}
		signatures := ctx.Checker.GetSignaturesOfType(exportType, checker.SignatureKindCall)
		if len(signatures) == 0 {
			continue
		}

		pipeableTargets := make(map[*checker.Signature]bool)
		hasPipeableSignature := make(map[*checker.Signature]bool)
		for _, dataFirst := range signatures {
			if !isEligibleDataFirstSignature(dataFirst) {
				continue
			}
			params := dataFirst.Parameters()
			for _, subjectIndex := range []int{0, len(params) - 1} {
				for _, candidate := range signatures {
					if candidate == dataFirst {
						continue
					}
					if typeparser.MatchesPipeableSignature(ctx.TypeParser, dataFirst, candidate, subjectIndex, nil) {
						hasPipeableSignature[dataFirst] = true
						pipeableTargets[candidate] = true
					}
				}
			}
		}

		for _, signature := range signatures {
			if !isEligibleDataFirstSignature(signature) || pipeableTargets[signature] || hasPipeableSignature[signature] {
				continue
			}
			if !isSignatureDeclaredInSourceFile(signature, ctx.SourceFile) && !hasLocalImplementationSyntax(ctx, target) {
				continue
			}
			diagnostics = append(diagnostics, ctx.NewDiagnostic(
				ctx.SourceFile,
				ctx.GetErrorRange(location),
				tsdiag.Exported_function_0_has_no_pipeable_overload_corresponding_to_its_signature_1_effect_missingPipeableSignature,
				nil, ast.TSGetSymbolName(exportSymbol), ctx.Checker.SignatureToStringEx(signature, location, checker.TypeFormatFlagsWriteArrowStyleSignature, nil),
			))
		}
	}

	return diagnostics
}

func localExportTarget(ctx *rule.Context, exportSymbol *ast.Symbol) (*ast.Symbol, *ast.Node) {
	if exportSymbol == nil {
		return nil, nil
	}

	target := exportSymbol
	if ast.TSGetSymbolFlags(target)&ast.SymbolFlagsAlias != 0 {
		target = ctx.Checker.GetAliasedSymbol(target)
	}
	if target == nil {
		return nil, nil
	}

	var targetDeclaration *ast.Node
	for _, declaration := range ast.TSGetSymbolDeclarations(target) {
		if declaration != nil && ast.GetSourceFileOfNode(declaration) == ctx.SourceFile {
			targetDeclaration = declaration
			break
		}
	}
	if targetDeclaration == nil {
		return nil, nil
	}

	location := ast.GetNameOfDeclaration(ast.TSGetSymbolValueDeclaration(target))
	if location == nil {
		location = ast.GetNameOfDeclaration(targetDeclaration)
	}
	if location == nil {
		location = targetDeclaration
	}
	return target, location
}

func isEligibleDataFirstSignature(signature *checker.Signature) bool {
	return signature != nil && !signature.HasRestParameter() && len(signature.Parameters()) >= 2
}

// isSignatureDeclaredInSourceFile reports whether sourceFile declares the call signature. A signature that another
// file declares (the result of a factory, a type imported for an annotation, a value assigned to a new export) is
// reported in the exporting file only when hasLocalImplementationSyntax holds for the export.
func isSignatureDeclaredInSourceFile(signature *checker.Signature, sourceFile *ast.SourceFile) bool {
	declaration := signature.Declaration()
	return declaration != nil && ast.GetSourceFileOfNode(declaration) == sourceFile
}

// hasLocalImplementationSyntax is a syntax test on the exported value. It reports whether the value is a variable or
// an inline default export of the source file whose expression is an arrow function, a function expression or a
// call of `dual`, with parentheses and type assertions skipped around the expression and around the callee. The
// rule treats these expressions as local implementations. It does not check where the body of a `dual` call comes
// from, and it does not look through another call, because that call can change the function it returns.
func hasLocalImplementationSyntax(ctx *rule.Context, target *ast.Symbol) bool {
	declaration := ast.TSGetSymbolValueDeclaration(target)
	if declaration == nil || ast.GetSourceFileOfNode(declaration) != ctx.SourceFile {
		return false
	}
	var expression *ast.Node
	switch declaration.Kind {
	case ast.KindVariableDeclaration:
		expression = declaration.Initializer()
	case ast.KindExportAssignment:
		expression = declaration.Expression()
	}
	if expression == nil {
		return false
	}
	expression = ast.SkipOuterExpressions(expression, ast.OEKAll)
	switch expression.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return true
	case ast.KindCallExpression:
		callee := ast.SkipOuterExpressions(expression.Expression(), ast.OEKAll)
		return ctx.TypeParser.IsNodeReferenceToEffectFunctionModuleApi(callee, "dual")
	}
	return false
}
