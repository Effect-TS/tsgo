use std::sync::LazyLock;

use ets_etscore::Severity;
use ets_rule::{Context, Rule};
use ets_shim::P;
use ets_shim::ast::{Diagnostic, Kind};
use ets_shim::diagnostics::{self as tsdiag, Message};

// go: internal/rules/global_random.go:11 GlobalRandom 195701ee59a9f2c1
pub static GLOBAL_RANDOM: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
    name: "globalRandom",
    group: "effectNative",
    description: "Warns when using Math.random() outside Effect generators instead of the Random service",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![tsdiag::THIS_CODE_USES_MATH_RANDOM_RANDOMNESS_IS_REPRESENTED_THROUGH_THE_EFFECT_RANDOM_SERVICE_EFFECT_GLOBAL_RANDOM.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> { run_global_random(ctx, false) },
}
});

// go: internal/rules/global_random.go:23 GlobalRandomInEffect 40a9dcc9f19f82fd
pub static GLOBAL_RANDOM_IN_EFFECT: LazyLock<Rule> = LazyLock::new(|| {
    Rule {
    name: "globalRandomInEffect",
    group: "effectNative",
    description: "Warns when using Math.random() inside Effect generators instead of the Random service",
    default_severity: Severity::Off,
    supported_effect: vec!["v3", "v4"],
    codes: vec![tsdiag::THIS_EFFECT_CODE_USES_MATH_RANDOM_RANDOMNESS_IS_REPRESENTED_THROUGH_THE_EFFECT_RANDOM_SERVICE_EFFECT_GLOBAL_RANDOM_IN_EFFECT.code()],
    replaced_by: vec![],
    run: |ctx: &mut Context<'_, '_>| -> Vec<P<Diagnostic>> { run_global_random(ctx, true) },
}
});

// go: internal/rules/global_random.go:35 runGlobalRandom 136f762a1f4f8d37
pub(crate) fn run_global_random(
    ctx: &mut Context<'_, '_>,
    check_in_effect: bool,
) -> Vec<P<Diagnostic>> {
    let mut message: &'static Message = &tsdiag::THIS_CODE_USES_MATH_RANDOM_RANDOMNESS_IS_REPRESENTED_THROUGH_THE_EFFECT_RANDOM_SERVICE_EFFECT_GLOBAL_RANDOM;
    if check_in_effect {
        message = &tsdiag::THIS_EFFECT_CODE_USES_MATH_RANDOM_RANDOMNESS_IS_REPRESENTED_THROUGH_THE_EFFECT_RANDOM_SERVICE_EFFECT_GLOBAL_RANDOM_IN_EFFECT;
    }

    let mut diags = Vec::new();

    let index = ctx.type_parser.node_index(ctx.source_file);
    let calls_in_effect = ctx.type_parser.call_expressions_in_effect(ctx.source_file);
    for (k, &node) in index.of_kind(Kind::CallExpression).iter().enumerate() {
        let in_effect = calls_in_effect[k];
        if in_effect == check_in_effect
            && ctx.type_parser.is_node_reference_to_global_member(
                node.as_call_expression().expression(),
                "Math",
                "random",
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
