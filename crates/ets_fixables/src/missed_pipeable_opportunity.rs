use std::sync::LazyLock;

use ets_etscore::ResolvedEffectPluginOptions;
use ets_fixable::{Context, FixAction, Fixable};
use ets_rewriter::Tracker;
use ets_rules::MissedPipeableOpportunityMatch;
use ets_shim::P;
use ets_shim::ast::SourceFile;
use ets_shim::diagnostics::{self as tsdiag, Message};
use ets_shim::ls::CodeAction;

/// Rust-only: the fixable's message (Go spells it out in `ErrorCodes`).
static MESSAGE: &Message = &tsdiag::THIS_NESTED_CALL_STRUCTURE_HAS_A_PIPEABLE_FORM_0_PIPE_REPRESENTS_THE_SAME_CALL_SEQUENCE_IN_PIPE_STYLE_AND_MAY_BE_EASIER_TO_READ_EFFECT_MISSED_PIPEABLE_OPPORTUNITY;

// go: internal/fixables/missed_pipeable_opportunity.go:12 MissedPipeableOpportunityFix 35af22400f2b40b0
pub static MISSED_PIPEABLE_OPPORTUNITY_FIX: LazyLock<Fixable> = LazyLock::new(|| Fixable {
    name: "missedPipeableOpportunity",
    description: "Convert to pipe style",
    error_codes: vec![MESSAGE.code()],
    fix_ids: vec!["missedPipeableOpportunity_fix"],
    run: run_missed_pipeable_opportunity_fix,
});

// go: internal/fixables/missed_pipeable_opportunity.go:20 runMissedPipeableOpportunityFix 0c32f2acead3b839
fn run_missed_pipeable_opportunity_fix(ctx: &mut Context<'_, '_>) -> Vec<CodeAction> {
    let sf = ctx.source_file;

    let mut min_arg_count = 2;
    let effect_config = ctx.options;
    if effect_config.is_some() {
        min_arg_count = ResolvedEffectPluginOptions::get_pipeable_min_arg_count(effect_config);
    }

    let matches =
        ets_rules::analyze_missed_pipeable_opportunity(&mut ctx.type_parser, sf, min_arg_count);

    let mut matched: Option<MissedPipeableOpportunityMatch> = None;
    for m in matches {
        let diag_range = m.location;
        if diag_range.intersects(ctx.span) || ctx.span.contained_by(diag_range) {
            matched = Some(m);
            break;
        }
    }
    let Some(matched) = matched else {
        return Vec::new();
    };

    if let Some(action) = ctx.new_fix_action(FixAction {
        description: "Convert to pipe style".to_string(),
        run: Box::new(move |tracker| {
            build_missed_pipeable_replacement(tracker, sf, &matched);
        }),
    }) {
        return vec![action];
    }
    Vec::new()
}

// go: internal/fixables/missed_pipeable_opportunity.go:58 buildMissedPipeableReplacement b433b8e7066c9add
// buildMissedPipeableReplacement replaces the reported node with the
// matched steps piped from their input via tracker.PipePipingFlowTransformations.
fn build_missed_pipeable_replacement(
    tracker: &mut Tracker,
    sf: P<SourceFile>,
    m: &MissedPipeableOpportunityMatch,
) {
    tracker.pipe_piping_flow_transformations(
        Some(sf),
        Some(m.node),
        Some(&m.flow),
        m.pipeable_start_index,
        m.pipeable_end_index,
        m.reported_count,
    );
}
