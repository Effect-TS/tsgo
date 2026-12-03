use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind};
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::EffectContextFlags;

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE: &Message = &tsdiag::THIS_CODE_USES_CRYPTO_RANDOM_UUID_PREFER_SECURE_RANDOM_FROM_EFFECT_SLASHCRYPTO_INSTEAD_EFFECT_CRYPTO_RANDOM_UUID;

/// Rust-only: the rule's message (Go spells it out at each use).
static MESSAGE_IN_EFFECT: &Message = &tsdiag::THIS_EFFECT_CODE_USES_CRYPTO_RANDOM_UUID_PREFER_SECURE_RANDOM_FROM_EFFECT_SLASHCRYPTO_INSTEAD_EFFECT_CRYPTO_RANDOM_UUID_IN_EFFECT;

// go: internal/rules/crypto_random_uuid.go:12 CryptoRandomUUID 88330c3cf8a80c1e
pub static CRYPTO_RANDOM_UUID: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "cryptoRandomUUID",
    group: "effectNative",
    description: "Warns when using crypto.randomUUID() outside Effect generators instead of SecureRandom from effect/crypto",
    default_severity: Severity::Off,
    supported_effect: vec!["v4"],
    codes: vec![MESSAGE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> { run_crypto_random_uuid(ctx, false) },
});

// go: internal/rules/crypto_random_uuid.go:24 CryptoRandomUUIDInEffect dcb885c3a5283e9f
pub static CRYPTO_RANDOM_UUID_IN_EFFECT: LazyLock<Rule> = LazyLock::new(|| Rule {
    name: "cryptoRandomUUIDInEffect",
    group: "effectNative",
    description: "Warns when using crypto.randomUUID() inside Effect generators instead of SecureRandom from effect/crypto",
    default_severity: Severity::Off,
    supported_effect: vec!["v4"],
    codes: vec![MESSAGE_IN_EFFECT.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> { run_crypto_random_uuid(ctx, true) },
});

// go: internal/rules/crypto_random_uuid.go:36 runCryptoRandomUUID 6c66e4a05d7baba4
pub(crate) fn run_crypto_random_uuid(
    ctx: &mut Context<'_, '_>,
    check_in_effect: bool,
) -> Vec<P<Diagnostic>> {
    let mut message: &'static Message = MESSAGE;
    if check_in_effect {
        message = MESSAGE_IN_EFFECT;
    }

    let mut diags = Vec::new();

    let index = ctx.type_parser.node_index(ctx.source_file);
    for &node in index.of_kind(Kind::CallExpression) {
        let call = node.as_call_expression();
        let in_effect =
            ctx.type_parser.get_effect_context_flags(node).intersects(EffectContextFlags::InEffect);
        if in_effect == check_in_effect
            && ctx.type_parser.is_node_reference_to_global_member(
                call.expression(),
                "crypto",
                "randomUUID",
            )
        {
            diags.push(ctx.new_diagnostic(
                ctx.source_file,
                ets_shim::scanner::get_error_range_for_node(ctx.source_file, node),
                message,
                &[],
                &[],
            ));
        }
    }

    diags
}
