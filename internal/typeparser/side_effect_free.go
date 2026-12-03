package typeparser

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// IsSideEffectFreeExpression reports whether evaluating node cannot run
// code: identifiers, literals and non-optional property accesses on them.
func IsSideEffectFreeExpression(node *ast.Node) bool {
	node = ast.SkipParentheses(node)
	switch node.Kind {
	case ast.KindIdentifier,
		ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral,
		ast.KindNoSubstitutionTemplateLiteral, ast.KindRegularExpressionLiteral,
		ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword:
		return true
	case ast.KindPrefixUnaryExpression:
		prefix := node.AsPrefixUnaryExpression()
		return prefix.Operator == ast.KindMinusToken && prefix.Operand.Kind == ast.KindNumericLiteral
	case ast.KindPropertyAccessExpression:
		return node.Flags&ast.NodeFlagsOptionalChain == 0 && IsSideEffectFreeExpression(node.Expression())
	}
	return false
}
