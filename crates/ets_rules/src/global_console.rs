use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind};
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_typeparser::EffectContextFlags;

// go: internal/rules/global_console.go:14 globalConsoleMethods a4bddd6ebd62a5dc
// globalConsoleMethods lists the keys of globalConsoleMethodAlternatives. A call
// references at most one of them, so their order does not matter.
pub(crate) static GLOBAL_CONSOLE_METHODS: &[&str] =
    &["log", "warn", "error", "info", "debug", "trace"];

// go: internal/rules/global_console.go:16 globalConsoleMethodAlternatives b980ad841c4a5976
// Rust: Go's map is a slice in Go's literal order, looked up by method name.
pub(crate) static GLOBAL_CONSOLE_METHOD_ALTERNATIVES: &[(&str, &str)] = &[
    ("log", "Effect.log or Logger"),
    ("warn", "Effect.logWarning or Logger"),
    ("error", "Effect.logError or Logger"),
    ("info", "Effect.logInfo or Logger"),
    ("debug", "Effect.logDebug or Logger"),
    ("trace", "Effect.logTrace or Logger"),
];

// go: internal/rules/global_console.go:25 GlobalConsole 5b8ccd1e25e88dd1
pub static GLOBAL_CONSOLE: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
    name: "globalConsole",
    group: "effectNative",
    description: "Warns when using console methods outside Effect generators instead of Effect.log/Logger",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![tsdiag::THIS_CODE_USES_CONSOLE_1_THE_CORRESPONDING_EFFECT_LOGGING_API_IS_0_EFFECT_GLOBAL_CONSOLE.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> { run_global_console(ctx, false) },
}
});

// go: internal/rules/global_console.go:37 GlobalConsoleInEffect 693a9969c5bc73a1
pub static GLOBAL_CONSOLE_IN_EFFECT: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
    name: "globalConsoleInEffect",
    group: "effectNative",
    description: "Warns when using console methods inside Effect generators instead of Effect.log/Logger",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![tsdiag::THIS_EFFECT_CODE_USES_CONSOLE_1_LOGGING_IN_EFFECT_CODE_IS_REPRESENTED_THROUGH_0_EFFECT_GLOBAL_CONSOLE_IN_EFFECT.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> { run_global_console(ctx, true) },
}
});

// go: internal/rules/global_console.go:49 runGlobalConsole c1488926f16e687d
pub(crate) fn run_global_console(
    ctx: &mut Context<'_, '_>,
    check_in_effect: bool,
) -> Vec<P<Diagnostic>> {
    let mut message: &'static Message =
        &tsdiag::THIS_CODE_USES_CONSOLE_1_THE_CORRESPONDING_EFFECT_LOGGING_API_IS_0_EFFECT_GLOBAL_CONSOLE;
    if check_in_effect {
        message = &tsdiag::THIS_EFFECT_CODE_USES_CONSOLE_1_LOGGING_IN_EFFECT_CODE_IS_REPRESENTED_THROUGH_0_EFFECT_GLOBAL_CONSOLE_IN_EFFECT;
    }

    let mut diags = Vec::new();

    let index = ctx.type_parser.node_index(ctx.source_file);
    for &node in index.of_kind(Kind::CallExpression) {
        let in_effect = ctx.type_parser.get_effect_context_flags(node)
            & EffectContextFlags::InEffect
            != EffectContextFlags::None;
        if in_effect == check_in_effect {
            let method = ctx.type_parser.global_member_referenced_by_node(
                node.as_call_expression().expression(),
                "console",
                GLOBAL_CONSOLE_METHODS,
            );
            if !method.is_empty() {
                // Rust: Go's map lookup.
                let alternative = GLOBAL_CONSOLE_METHOD_ALTERNATIVES
                    .iter()
                    .find(|&&(name, _)| name == method)
                    .map_or("", |&(_, alternative)| alternative);
                diags.push(ctx.new_diagnostic(
                    ctx.source_file,
                    ets_shim::scanner::get_error_range_for_node(ctx.source_file, node),
                    message,
                    &[],
                    &[alternative, method],
                ));
            }
        }
    }

    diags
}
