// Package rules contains all Effect diagnostic rule implementations.
package rules

import (
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
)

// EffectInFailure detects when an Effect type appears in the failure (E) channel
// of another Effect. Putting Effect computations in the failure channel is not
// intended; only failure types should appear there.
var EffectInFailure = rule.Rule{
	Name:            "effectInFailure",
	Group:           "antipattern",
	Description:     "Warns when an Effect is used inside an Effect failure channel",
	DefaultSeverity: etscore.SeverityWarning,
	SupportedEffect: []string{"v3", "v4"},
	Codes:           []int32{tsdiag.The_error_channel_contains_an_Effect_0_Putting_Effect_computations_in_the_failure_channel_is_not_intended_keep_only_failure_types_there_effect_effectInFailure.Code()},
	Run: func(ctx *rule.Context) []*ast.Diagnostic {
		var diags []*ast.Diagnostic

		// Post-order walk: children are processed before parents so that
		// the shouldSkipBecauseChildMatched mechanism can suppress redundant
		// diagnostics on parent nodes. The reverse of the walk order is a
		// post-order walk that visits the children of a node from last to
		// first.
		shouldSkip := map[*ast.Node]bool{}
		nodes := ctx.TypeParser.NodeIndex(ctx.SourceFile).All()
		for k := nodes.Len() - 1; k >= 0; k-- {
			node := nodes.At(k)

			// If a child already matched, propagate skip to parent and continue
			if shouldSkip[node] {
				if node.Parent != nil {
					shouldSkip[node.Parent] = true
				}
				continue
			}

			if _, ok := typeparser.TypeEquivalentNode(node); ok {
				continue
			}

			// Declared-type prefilter: skip the expensive flow-analysis query
			// for reference nodes that conclusively cannot have a strict
			// Effect flow type. Skipped nodes can never match, so no
			// shouldSkip bookkeeping is needed.
			if !ctx.TypeParser.NodeCouldBeStrictEffect(node) {
				continue
			}

			effect := ctx.TypeParser.StrictEffectTypeAtLocation(node)
			if effect == nil {
				continue
			}

			// Check if any union member of the failure channel (E) is a strict Effect type
			failureMembers := ctx.TypeParser.UnrollUnionMembers(effect.E())
			memberWithEffect := findFirstStrictEffect(ctx.TypeParser, ctx.Checker, failureMembers)
			if memberWithEffect == nil {
				continue
			}

			diag := ctx.NewDiagnostic(
				ctx.SourceFile,
				ctx.GetErrorRange(node),
				tsdiag.The_error_channel_contains_an_Effect_0_Putting_Effect_computations_in_the_failure_channel_is_not_intended_keep_only_failure_types_there_effect_effectInFailure,
				nil,
				ctx.Checker.TypeToString(memberWithEffect),
			)
			diags = append(diags, diag)

			// Mark parent to skip redundant reporting
			if node.Parent != nil {
				shouldSkip[node.Parent] = true
			}
		}

		return diags
	},
}
