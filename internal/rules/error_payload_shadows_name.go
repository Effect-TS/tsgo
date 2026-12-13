package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

var ErrorPayloadShadowsName = rule.Rule{
	Name:            "errorPayloadShadowsName",
	Group:           "correctness",
	Description:     "Detects error payload fields named `name` that shadow the error's own name",
	DefaultSeverity: etscore.SeveritySuggestion,
	SupportedEffect: []string{"v3", "v4"},
	Codes: []int32{
		tsdiag.The_payload_field_name_shadows_this_error_s_own_name_so_logs_and_String_error_show_the_field_value_instead_of_the_error_type_Consider_renaming_it_effect_errorPayloadShadowsName.Code(),
		tsdiag.The_payload_field_name_is_declared_here_effect_errorPayloadShadowsName.Code(),
	},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		matches := AnalyzeErrorPayloadShadowsName(ctx.TypeParser, ctx.Checker, ctx.SourceFile)
		diags := make([]*ast.Diagnostic, len(matches))
		for i, match := range matches {
			related := make([]*ast.Diagnostic, len(match.NameDeclarations))
			for j, declaration := range match.NameDeclarations {
				declarationFile := ast.GetSourceFileOfNode(declaration)
				related[j] = ctx.NewDiagnostic(declarationFile, scanner.GetErrorRangeForNode(declarationFile, declaration.Name()), tsdiag.The_payload_field_name_is_declared_here_effect_errorPayloadShadowsName, nil)
			}
			diags[i] = ctx.NewDiagnostic(match.SourceFile, match.Location, tsdiag.The_payload_field_name_shadows_this_error_s_own_name_so_logs_and_String_error_show_the_field_value_instead_of_the_error_type_Consider_renaming_it_effect_errorPayloadShadowsName, related)
		}
		return diags
	},
}

type ErrorPayloadShadowsNameMatch struct {
	SourceFile *ast.SourceFile
	Location   core.TextRange
	// NameDeclarations are the declarations of the payload's `name` property.
	NameDeclarations []*ast.Node
}

// AnalyzeErrorPayloadShadowsName reports classes whose instances are Effect
// errors and whose constructor payload, as typed by the base constructor, has
// a `name` property. The match is on the class's `extends` element and carries
// the declarations of `name`.
func AnalyzeErrorPayloadShadowsName(tp *typeparser.TypeParser, c *checker.Checker, sf *ast.SourceFile) []ErrorPayloadShadowsNameMatch {
	var matches []ErrorPayloadShadowsNameMatch
	for _, node := range tp.NodeIndex(sf).All().All() {
		if node.Kind == ast.KindClassDeclaration || node.Kind == ast.KindClassExpression {
			nameProperty := errorPayloadNameProperty(tp, c, node)
			if nameProperty == nil || errorPayloadNameMatchesErrorName(c, nameProperty, errorPayloadErrorName(tp, node)) {
				continue
			}
			var nameDeclarations []*ast.Node
			for _, declaration := range ast.TSGetSymbolDeclarations(nameProperty) {
				if declaration.Name() != nil && ast.GetSourceFileOfNode(declaration) != nil {
					nameDeclarations = append(nameDeclarations, declaration)
				}
			}
			matches = append(matches, ErrorPayloadShadowsNameMatch{
				SourceFile:       sf,
				Location:         scanner.GetErrorRangeForNode(sf, ast.GetClassExtendsHeritageElement(node)),
				NameDeclarations: nameDeclarations,
			})
		}
	}
	return matches
}

// errorPayloadNameProperty returns the `name` property of the payload the
// class constructor accepts, when the class instances are Effect errors and
// the class does not extend another class, whose own declaration is reported.
func errorPayloadNameProperty(tp *typeparser.TypeParser, c *checker.Checker, classNode *ast.Node) *ast.Symbol {
	extends := ast.GetClassExtendsHeritageElement(classNode)
	// A declared constructor replaces the base's, so its parameters are not the payload.
	if extends == nil || ast.GetFirstConstructorWithBody(classNode) != nil {
		return nil
	}
	base := tp.GetSymbolAtLocation(extends.Expression())
	if base != nil && ast.TSGetSymbolFlags(base)&ast.SymbolFlagsAlias != 0 {
		base = c.GetAliasedSymbol(base)
	}
	if base != nil && ast.TSGetSymbolFlags(base)&ast.SymbolFlagsClass != 0 {
		return nil
	}
	classSymbol := checker.Checker_getSymbolOfDeclaration(c, classNode)
	if classSymbol == nil || tp.YieldableErrorType(c.GetDeclaredTypeOfSymbol(classSymbol)) == nil {
		return nil
	}
	for _, signature := range c.GetSignaturesOfType(c.GetTypeOfSymbol(classSymbol), checker.SignatureKindConstruct) {
		if len(signature.Parameters()) == 0 {
			continue
		}
		// Position 0 also reads a rest tuple (`...args: [props, options?]`), and an
		// optional payload is a union with `undefined` or `void`.
		for _, payload := range tp.UnrollUnionMembers(c.GetTypeAtPosition(signature, 0)) {
			if property := c.GetPropertyOfType(payload, "name"); property != nil {
				return property
			}
		}
	}
	return nil
}

// errorPayloadErrorName returns the string literal the error base uses as the
// error's name, when the class extends one of the known error bases directly.
func errorPayloadErrorName(tp *typeparser.TypeParser, classNode *ast.Node) *ast.Node {
	if result := tp.ExtendsDataTaggedError(classNode); result != nil {
		return result.KeyStringLiteral()
	}
	if result := tp.ExtendsSchemaTaggedError(classNode); result != nil {
		if tp.SupportedEffectVersion() == typeparser.EffectMajorV4 && result.KeyStringLiteral() != nil {
			return result.KeyStringLiteral()
		}
		return result.TagStringLiteral()
	}
	if result := tp.ExtendsSchemaError(classNode); result != nil {
		return result.KeyStringLiteral()
	}
	return nil
}

// errorPayloadNameMatchesErrorName reports whether the payload `name` is typed
// as the literal the error already has as its name, so it changes nothing.
func errorPayloadNameMatchesErrorName(c *checker.Checker, nameProperty *ast.Symbol, errorName *ast.Node) bool {
	if errorName == nil || !ast.IsStringLiteral(errorName) {
		return false
	}
	nameType := c.GetNonNullableType(c.GetTypeOfSymbol(nameProperty))
	if nameType == nil || nameType.Flags()&checker.TypeFlagsStringLiteral == 0 {
		return false
	}
	value, ok := nameType.AsLiteralType().Value().(string)
	return ok && value == errorName.Text()
}
