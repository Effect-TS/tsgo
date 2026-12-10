use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{self, Diagnostic, Kind, ModifierFlags, Node, OuterExpressionKinds};
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::TypeParser;

/// Rust-only: the rule's message (Go spells it out at each use), bound once so rustfmt lays out the `pub static`.
static MESSAGE: &Message = &tsdiag::THIS_LAYER_IS_A_STATIC_MEMBER_OF_THE_SERVICE_CLASS_0_SO_BUNDLERS_CANNOT_TREE_SHAKE_IT_AND_IT_IS_BUNDLED_WHEREVER_THE_SERVICE_IS_IMPORTED_MOVE_IT_TO_A_MODULE_LEVEL_DECLARATION_E_G_EXPORT_CONST_1_EFFECT_NO_STATIC_LAYER_ON_SERVICE;

// go: internal/rules/no_static_layer_on_service.go:13 NoStaticLayerOnService 55a354a861bd0b4d
pub static NO_STATIC_LAYER_ON_SERVICE: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "noStaticLayerOnService",
    group: "style",
    description: "Reports Effect layers stored as static members of service classes, which bundlers cannot tree-shake",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let mut diagnostics = Vec::new();
        let index = ctx.type_parser.node_index(ctx.source_file);
        for &cls in index.of_kind(Kind::ClassDeclaration) {
            let Some(cls_name) = cls.name() else {
                continue;
            };
            if !static_layer_class_has_static_member(cls)
                || !static_layer_is_service_class(ctx.type_parser, cls)
            {
                continue;
            }
            let class_name = ets_shim::scanner::get_text_of_node(cls_name);
            for &member in cls.members() {
                if !ast::has_syntactic_modifier(member, ModifierFlags::Static)
                    || !static_layer_is_layer_member(ctx.type_parser, member)
                {
                    continue;
                }
                // Rust: a member that passes `static_layer_is_layer_member` is a property, method or get
                // accessor, which always has a name (Go reads `member.Name()` without a nil check).
                let Some(member_name) = member.name() else {
                    continue;
                };
                diagnostics.push(ctx.new_diagnostic(
                    ctx.source_file,
                    ctx.get_error_range(member_name),
                    MESSAGE,
                    &[],
                    &[&class_name, &ets_shim::scanner::get_text_of_node(member_name)],
                ));
            }
        }
        diagnostics
    },
});

// go: internal/rules/no_static_layer_on_service.go:45 staticLayerClassHasStaticMember 7e22c7094ee12c39
pub(crate) fn static_layer_class_has_static_member(cls: P<Node>) -> bool {
    for &member in cls.members() {
        if ast::has_syntactic_modifier(member, ModifierFlags::Static) {
            return true;
        }
    }
    false
}

// go: internal/rules/no_static_layer_on_service.go:54 staticLayerIsServiceClass 6f2017180378c50d
pub(crate) fn static_layer_is_service_class(tp: &mut TypeParser<'_>, cls: P<Node>) -> bool {
    if ast::get_extends_heritage_clause_elements(cls).is_empty() {
        return false;
    }
    let Some(class_sym) = cls.name().and_then(|name| tp.get_symbol_at_location(name)) else {
        return false;
    };
    let class_type = tp.checker().get_type_of_symbol_at_location(class_sym, Some(cls));
    tp.service_type(class_type).is_some() || tp.context_tag(class_type).is_some()
}

// go: internal/rules/no_static_layer_on_service.go:66 staticLayerIsLayerMember c8638555bafa61ab
pub(crate) fn static_layer_is_layer_member(tp: &mut TypeParser<'_>, member: P<Node>) -> bool {
    match member.kind() {
        Kind::PropertyDeclaration => {
            let Some(init) = member.initializer() else {
                return false;
            };
            if let Some(stored_function) = static_layer_stored_function(init) {
                return static_layer_returns_layer(tp, stored_function);
            }
            let value_with_assertions = ast::skip_parentheses(init);
            tp.layer_type_at_location(value_with_assertions).is_some()
        }
        Kind::MethodDeclaration => {
            member.body().is_some() && static_layer_returns_layer(tp, member)
        }
        Kind::GetAccessor => static_layer_returns_layer(tp, member),
        _ => false,
    }
}

// go: internal/rules/no_static_layer_on_service.go:87 staticLayerStoredFunction 9460b06fec672823
pub(crate) fn static_layer_stored_function(init: P<Node>) -> Option<P<Node>> {
    let fn_ = ast::skip_outer_expressions(init, OuterExpressionKinds::All);
    if ast::is_function_expression_or_arrow_function(fn_) {
        return Some(fn_);
    }
    None
}

// go: internal/rules/no_static_layer_on_service.go:94 staticLayerReturnsLayer 242ca0bed19e4d82
// Rust: tsrs's `get_signature_from_declaration_exported` returns a signature for every function-like
// declaration (Go's nil check never fires for the methods, accessors and function expressions passed here).
pub(crate) fn static_layer_returns_layer(tp: &mut TypeParser<'_>, declaration: P<Node>) -> bool {
    let sig = tp.checker().get_signature_from_declaration_exported(declaration);
    let return_type = tp.checker().get_return_type_of_signature_exported(sig);
    tp.layer_type(return_type).is_some()
}
