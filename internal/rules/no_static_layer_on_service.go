package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

var NoStaticLayerOnService = rule.Rule{
	Name:            "noStaticLayerOnService",
	Group:           "style",
	Description:     "Reports Effect layers stored as static members of service classes, which bundlers cannot tree-shake",
	DefaultSeverity: etscore.SeverityOff,
	SupportedEffect: []string{"v3", "v4"},
	Codes:           []int32{tsdiag.This_layer_is_a_static_member_of_the_service_class_0_so_bundlers_cannot_tree_shake_it_and_it_is_bundled_wherever_the_service_is_imported_Move_it_to_a_module_level_declaration_e_g_export_const_1_effect_noStaticLayerOnService.Code()},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		var diagnostics []*ast.Diagnostic
		for _, cls := range ctx.TypeParser.NodeIndex(ctx.SourceFile).OfKind(ast.KindClassDeclaration).All() {
			if cls.Name() == nil || !staticLayerClassHasStaticMember(cls) || !staticLayerIsServiceClass(ctx.TypeParser, ctx.Checker, cls) {
				continue
			}
			className := scanner.GetTextOfNode(cls.Name())
			for _, member := range cls.Members() {
				if !ast.HasSyntacticModifier(member, ast.ModifierFlagsStatic) || !staticLayerIsLayerMember(ctx.TypeParser, ctx.Checker, member) {
					continue
				}
				diagnostics = append(diagnostics, ctx.NewDiagnostic(
					ctx.SourceFile,
					ctx.GetErrorRange(member.Name()),
					tsdiag.This_layer_is_a_static_member_of_the_service_class_0_so_bundlers_cannot_tree_shake_it_and_it_is_bundled_wherever_the_service_is_imported_Move_it_to_a_module_level_declaration_e_g_export_const_1_effect_noStaticLayerOnService,
					nil,
					className,
					scanner.GetTextOfNode(member.Name()),
				))
			}
		}
		return diagnostics
	},
}

func staticLayerClassHasStaticMember(cls *ast.Node) bool {
	for _, member := range cls.Members() {
		if ast.HasSyntacticModifier(member, ast.ModifierFlagsStatic) {
			return true
		}
	}
	return false
}

func staticLayerIsServiceClass(tp *typeparser.TypeParser, c *checker.Checker, cls *ast.Node) bool {
	if len(ast.GetExtendsHeritageClauseElements(cls)) == 0 {
		return false
	}
	classSym := tp.GetSymbolAtLocation(cls.Name())
	if classSym == nil {
		return false
	}
	classType := c.GetTypeOfSymbolAtLocation(classSym, cls)
	return tp.ServiceType(classType) != nil || tp.ContextTag(classType) != nil
}

func staticLayerIsLayerMember(tp *typeparser.TypeParser, c *checker.Checker, member *ast.Node) bool {
	switch member.Kind {
	case ast.KindPropertyDeclaration:
		init := member.Initializer()
		if init == nil {
			return false
		}
		if storedFunction := staticLayerStoredFunction(init); storedFunction != nil {
			return staticLayerReturnsLayer(tp, c, storedFunction)
		}
		valueWithAssertions := ast.SkipParentheses(init)
		return tp.LayerTypeAtLocation(valueWithAssertions) != nil
	case ast.KindMethodDeclaration:
		return member.Body() != nil && staticLayerReturnsLayer(tp, c, member)
	case ast.KindGetAccessor:
		return staticLayerReturnsLayer(tp, c, member)
	default:
		return false
	}
}

func staticLayerStoredFunction(init *ast.Node) *ast.Node {
	if fn := ast.SkipOuterExpressions(init, ast.OEKAll); ast.IsFunctionExpressionOrArrowFunction(fn) {
		return fn
	}
	return nil
}

func staticLayerReturnsLayer(tp *typeparser.TypeParser, c *checker.Checker, declaration *ast.Node) bool {
	sig := c.GetSignatureFromDeclaration(declaration)
	if sig == nil {
		return false
	}
	return tp.LayerType(c.GetReturnTypeOfSignature(sig)) != nil
}
