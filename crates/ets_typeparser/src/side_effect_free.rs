use ets_shim::ast::{self, Kind, Node, NodeFlags};
use ets_shim::core::P;

// go: internal/typeparser/side_effect_free.go:7 IsSideEffectFreeExpression a1e53c877d4f5372
// IsSideEffectFreeExpression reports whether evaluating node cannot run
// code: identifiers, literals and non-optional property accesses on them.
pub fn is_side_effect_free_expression(node: P<Node>) -> bool {
    let node = ast::skip_parentheses(node);
    match node.kind() {
        Kind::Identifier
        | Kind::StringLiteral
        | Kind::NumericLiteral
        | Kind::BigIntLiteral
        | Kind::NoSubstitutionTemplateLiteral
        | Kind::RegularExpressionLiteral
        | Kind::TrueKeyword
        | Kind::FalseKeyword
        | Kind::NullKeyword => true,
        Kind::PrefixUnaryExpression => {
            let prefix = node.as_prefix_unary_expression();
            prefix.operator() == Kind::MinusToken && prefix.operand().kind() == Kind::NumericLiteral
        }
        Kind::PropertyAccessExpression => {
            !node.flags().intersects(NodeFlags::OptionalChain)
                && is_side_effect_free_expression(
                    node.expression().expect("a property access has an expression"),
                )
        }
        _ => false,
    }
}
