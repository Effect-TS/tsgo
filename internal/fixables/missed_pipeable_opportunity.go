package fixables

import (
	"github.com/effect-ts/tsgo/internal/fixable"
	"github.com/effect-ts/tsgo/internal/rewriter"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/ls"
)

var MissedPipeableOpportunityFix = fixable.Fixable{
	Name:        "missedPipeableOpportunity",
	Description: "Convert to pipe style",
	ErrorCodes:  []int32{tsdiag.This_nested_call_structure_has_a_pipeable_form_0_pipe_represents_the_same_call_sequence_in_pipe_style_and_may_be_easier_to_read_effect_missedPipeableOpportunity.Code()},
	FixIDs:      []string{"missedPipeableOpportunity_fix"},
	Run:         runMissedPipeableOpportunityFix,
}

func runMissedPipeableOpportunityFix(ctx *fixable.Context) []ls.CodeAction {
	c := ctx.Checker

	sf := ctx.SourceFile

	minArgCount := 2
	effectConfig := ctx.Options
	if effectConfig != nil {
		minArgCount = effectConfig.GetPipeableMinArgCount()
	}

	matches := rules.AnalyzeMissedPipeableOpportunity(ctx.TypeParser, c, sf, minArgCount)

	var match *rules.MissedPipeableOpportunityMatch
	for i := range matches {
		diagRange := matches[i].Location
		if diagRange.Intersects(ctx.Span) || ctx.Span.ContainedBy(diagRange) {
			match = &matches[i]
			break
		}
	}
	if match == nil {
		return nil
	}

	if action := ctx.NewFixAction(fixable.FixAction{
		Description: "Convert to pipe style",
		Run: func(tracker *rewriter.Tracker) {
			buildMissedPipeableReplacement(tracker, sf, match)
		},
	}); action != nil {
		return []ls.CodeAction{*action}
	}
	return nil
}

// buildMissedPipeableReplacement replaces the reported node with the
// matched steps piped from their input via tracker.PipePipingFlowTransformations.
func buildMissedPipeableReplacement(tracker *rewriter.Tracker, sf *ast.SourceFile, match *rules.MissedPipeableOpportunityMatch) {
	tracker.PipePipingFlowTransformations(sf, match.Node, match.Flow, match.PipeableStartIndex, match.PipeableEndIndex, match.ReportedCount)
}
