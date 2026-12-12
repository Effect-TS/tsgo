use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{self, Diagnostic, Kind, Node, SourceFile, Symbol, SymbolFlags};
use ets_shim::checker::{LiteralValue, SignatureKind, TypeFlags};
use ets_shim::core::TextRange;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::{EffectMajorVersion, TypeParser, get_symbol_of_declaration};

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::THE_PAYLOAD_FIELD_NAME_SHADOWS_THIS_ERROR_S_OWN_NAME_SO_LOGS_AND_STRING_ERROR_SHOW_THE_FIELD_VALUE_INSTEAD_OF_THE_ERROR_TYPE_CONSIDER_RENAMING_IT_EFFECT_ERROR_PAYLOAD_SHADOWS_NAME;

// go: internal/rules/error_payload_shadows_name.go:14 ErrorPayloadShadowsName 0cc9a16a597c02b0
pub static ERROR_PAYLOAD_SHADOWS_NAME: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "errorPayloadShadowsName",
    group: "correctness",
    description: "Detects error payload fields named `name` that shadow the error's own name",
    default_severity: Severity::Suggestion,
    supported_effect: vec!["v3", "v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> {
        let source_file = ctx.source_file;
        let matches = analyze_error_payload_shadows_name(ctx.type_parser, source_file);
        let mut diags = Vec::with_capacity(matches.len());
        for m in &matches {
            diags.push(ctx.new_diagnostic(m.source_file, m.location, MESSAGE, &[], &[]));
        }
        diags
    },
});

// go: internal/rules/error_payload_shadows_name.go:31 ErrorPayloadShadowsNameMatch 1918cffe8982cde2
#[derive(Clone)]
pub struct ErrorPayloadShadowsNameMatch {
    pub source_file: P<SourceFile>,
    pub location: TextRange,
}

// go: internal/rules/error_payload_shadows_name.go:40 AnalyzeErrorPayloadShadowsName 9fb15484814940bb
//
// Rust: Go's checker argument is the parser's checker (`tp.checker()`).
pub fn analyze_error_payload_shadows_name(
    tp: &mut TypeParser<'_>,
    sf: P<SourceFile>,
) -> Vec<ErrorPayloadShadowsNameMatch> {
    let mut matches = Vec::new();
    let index = tp.node_index(sf);
    for &node in index.all() {
        if node.kind() == Kind::ClassDeclaration || node.kind() == Kind::ClassExpression {
            let Some(name_property) = error_payload_name_property(tp, node) else {
                continue;
            };
            let error_name = error_payload_error_name(tp, node);
            if error_payload_name_matches_error_name(tp, name_property, error_name) {
                continue;
            }
            let mut location = node;
            for &declaration in name_property.declarations() {
                if let Some(name) = declaration.name()
                    && ast::get_source_file_of_node(declaration) == Some(sf)
                    && declaration.pos() >= node.pos()
                    && declaration.end() <= node.end()
                {
                    location = name;
                    break;
                }
            }
            matches.push(ErrorPayloadShadowsNameMatch {
                source_file: sf,
                location: ets_shim::scanner::get_error_range_for_node(sf, location),
            });
        }
    }
    matches
}

// go: internal/rules/error_payload_shadows_name.go:67 errorPayloadNameProperty 4f2c76862f73767b
pub(crate) fn error_payload_name_property(
    tp: &mut TypeParser<'_>,
    class_node: P<Node>,
) -> Option<P<Symbol>> {
    // A declared constructor replaces the base's, so its parameters are not the payload.
    let extends = ast::get_class_extends_heritage_element(class_node)?;
    if ast::get_first_constructor_with_body(class_node).is_some() {
        return None;
    }
    let mut base =
        tp.get_symbol_at_location(extends.as_expression_with_type_arguments().expression());
    if let Some(symbol) = base
        && symbol.flags().intersects(SymbolFlags::Alias)
    {
        base = Some(tp.checker().get_aliased_symbol(symbol));
    }
    if base.is_some_and(|symbol| symbol.flags().intersects(SymbolFlags::Class)) {
        return None;
    }
    let class_symbol = get_symbol_of_declaration(tp.checker(), class_node)?;
    let instance_type = tp.checker().get_declared_type_of_symbol_exported(class_symbol);
    tp.yieldable_error_type(instance_type)?;
    let class_type = tp.checker().get_type_of_symbol_exported(class_symbol);
    let signatures =
        tp.checker().get_signatures_of_type_exported(class_type, SignatureKind::Construct);
    for &signature in signatures {
        if signature.parameters().is_empty() {
            continue;
        }
        // Position 0 also reads a rest tuple (`...args: [props, options?]`), and an
        // optional payload is a union with `undefined` or `void`.
        let payload_type = tp.checker().get_type_at_position_exported(signature, 0);
        for payload in tp.unroll_union_members(payload_type).unwrap_or_default() {
            if let Some(property) = tp.checker().get_property_of_type_exported(payload, "name") {
                return Some(property);
            }
        }
    }
    None
}

// go: internal/rules/error_payload_shadows_name.go:101 errorPayloadErrorName 00fa683296435230
pub(crate) fn error_payload_error_name(
    tp: &mut TypeParser<'_>,
    class_node: P<Node>,
) -> Option<P<Node>> {
    if let Some(result) = tp.extends_data_tagged_error(class_node) {
        return result.key_string_literal();
    }
    if let Some(result) = tp.extends_schema_tagged_error(class_node) {
        if tp.supported_effect_version() == EffectMajorVersion::V4
            && result.key_string_literal().is_some()
        {
            return result.key_string_literal();
        }
        return result.tag_string_literal();
    }
    if let Some(result) = tp.extends_schema_error(class_node) {
        return result.key_string_literal();
    }
    None
}

// go: internal/rules/error_payload_shadows_name.go:119 errorPayloadNameMatchesErrorName eb1079c631c5849f
pub(crate) fn error_payload_name_matches_error_name(
    tp: &mut TypeParser<'_>,
    name_property: P<Symbol>,
    error_name: Option<P<Node>>,
) -> bool {
    let Some(error_name) = error_name else {
        return false;
    };
    if !ast::is_string_literal(error_name) {
        return false;
    }
    let property_type = tp.checker().get_type_of_symbol_exported(name_property);
    let name_type = tp.checker().get_non_nullable_type(property_type);
    if !name_type.flags().intersects(TypeFlags::StringLiteral) {
        return false;
    }
    matches!(name_type.as_literal_type().value(), Some(LiteralValue::String(value)) if value == error_name.text())
}
