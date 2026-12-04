// Package etsoxlintrunner exposes Effect diagnostics and suggestions to Oxlint.
package etsoxlintrunner

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/effectconfigraw"
	"github.com/effect-ts/tsgo/internal/fixable"
	"github.com/effect-ts/tsgo/internal/fixables"
	"github.com/effect-ts/tsgo/internal/rulerunner"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/lsp/lsproto"
)

func init() {
	// Oxlint loads this runner without the automatic checker diagnostics hooks.
	effectconfigraw.Register()
}

// ReportedDiagnostic is a runner-neutral diagnostic ready for an external integration.
type ReportedDiagnostic struct {
	Range              core.TextRange
	MessageID          string
	Description        string
	RelatedInformation []ReportedRelatedInformation
	Suggestions        func() []ReportedSuggestion
}

// ReportedSuggestion is an independently selectable correction for a diagnostic.
type ReportedSuggestion struct {
	Description string
	Edits       []ReportedEdit
}

// ReportedEdit replaces Range with Text.
type ReportedEdit struct {
	Range core.TextRange
	Text  string
}

// ReportedRelatedInformation is a location and message related to a reported diagnostic.
type ReportedRelatedInformation struct {
	FileName    string
	Range       core.TextRange
	Description string
}

// DiagnosticAdapter provides integration-specific message localization and reporting.
type DiagnosticAdapter struct {
	Message func(*ast.Diagnostic) string
	Report  func(ReportedDiagnostic)
}

// RunRule executes one Effect rule with the supplied program checker.
func RunRule(
	ctx context.Context,
	program *compiler.Program,
	c *checker.Checker,
	sf *ast.SourceFile,
	options *etscore.EffectPluginOptions,
	ruleName string,
) ([]*ast.Diagnostic, error) {
	file := prepareFile(program, c, sf, options)
	return file.Run(ctx, c, []string{ruleName}, file.minSeverity)
}

// normalizeOptions turns on diagnostics with every Effect rule at error and
// unusedDirective off: Oxlint configures each rule itself, and runs one rule
// per call, so the selected rule is the one reported.
func normalizeOptions(options *etscore.EffectPluginOptions) etscore.EffectPluginOptions {
	if options == nil {
		options = etscore.ParseFromPlugins([]any{map[string]any{"name": etscore.EffectPluginName}})
	}

	normalized := *options
	normalized.Diagnostics = true
	normalized.DiagnosticSeverity = make(map[string]etscore.Severity, len(rules.All)+1)
	for i := range rules.All {
		normalized.DiagnosticSeverity[rules.All[i].Name] = etscore.SeverityError
	}
	normalized.DiagnosticSeverity["unusedDirective"] = etscore.SeverityOff
	normalized.Overrides = append([]etscore.Override(nil), options.Overrides...)
	for i := range normalized.Overrides {
		normalized.Overrides[i].Options.DiagnosticSeverity = nil
	}
	return normalized
}

// preparedFile is the setup that the rules of one file share: Oxlint runs
// every rule of a file in a row on the same checker, one call per rule.
type preparedFile struct {
	*rulerunner.File
	sf          *ast.SourceFile
	options     *etscore.EffectPluginOptions
	minSeverity etscore.Severity
}

// prepareFile returns the setup of sf, reusing the one the previous rule
// prepared on c for the same file and options.
func prepareFile(program *compiler.Program, c *checker.Checker, sf *ast.SourceFile, options *etscore.EffectPluginOptions) *preparedFile {
	if file, ok := typeparser.RunnerFile(c).(*preparedFile); ok && file.sf == sf && file.options == options {
		return file
	}
	normalized := normalizeOptions(options)
	file := &preparedFile{
		File:        rulerunner.PrepareFile(program, sf, &normalized),
		sf:          sf,
		options:     options,
		minSeverity: rulerunner.MinVisibleSeverity(&normalized),
	}
	// The rules of the previous file are done with its results.
	typeparser.ReleaseFileStores(c)
	typeparser.SetRunnerFile(c, file)
	return file
}

// RunRuleAndReport executes one Effect rule and reports converted diagnostics through adapter.
func RunRuleAndReport(
	ctx context.Context,
	program *compiler.Program,
	c *checker.Checker,
	sf *ast.SourceFile,
	options *etscore.EffectPluginOptions,
	ruleName string,
	adapter DiagnosticAdapter,
) error {
	if adapter.Message == nil {
		return errors.New("diagnostic adapter Message callback is required")
	}
	if adapter.Report == nil {
		return errors.New("diagnostic adapter Report callback is required")
	}
	file := prepareFile(program, c, sf, options)
	diagnostics, err := file.Run(ctx, c, []string{ruleName}, file.minSeverity)
	if err != nil {
		return err
	}
	reportDiagnostics(ctx, diagnostics, ruleName, program, c, sf, file.EffectiveConfig, adapter)
	return nil
}

func reportDiagnostics(
	ctx context.Context,
	diagnostics []*ast.Diagnostic,
	ruleName string,
	program *compiler.Program,
	c *checker.Checker,
	sf *ast.SourceFile,
	options *etscore.ResolvedEffectPluginOptions,
	adapter DiagnosticAdapter,
) {
	for _, diagnostic := range diagnostics {
		adapter.Report(ReportedDiagnostic{
			Range:              diagnostic.Loc(),
			MessageID:          fmt.Sprintf("TS%d", diagnostic.Code()),
			Description:        diagnosticDescription(diagnostic, ruleName, adapter),
			RelatedInformation: reportedRelatedInformation(diagnostic, ruleName, adapter),
			Suggestions: func() []ReportedSuggestion {
				return reportedSuggestions(ctx, program, c, sf, options, diagnostic)
			},
		})
	}
}

func reportedSuggestions(
	ctx context.Context,
	program *compiler.Program,
	c *checker.Checker,
	sf *ast.SourceFile,
	options *etscore.ResolvedEffectPluginOptions,
	diagnostic *ast.Diagnostic,
) []ReportedSuggestion {
	tp := typeparser.NewTypeParser(program, c)
	fixCtx := fixable.NewStandaloneContext(ctx, sf, diagnostic.Loc(), diagnostic.Code(), options, program, c, tp)
	var suggestions []ReportedSuggestion
	for _, provider := range fixables.ByErrorCode(diagnostic.Code()) {
		if provider.Name == "effectDisable" {
			continue
		}
		for _, action := range provider.Run(fixCtx) {
			edits := reportedEdits(fixCtx, action.Changes)
			if len(edits) == 0 {
				continue
			}
			suggestions = append(suggestions, ReportedSuggestion{
				Description: action.Description,
				Edits:       edits,
			})
		}
	}
	return suggestions
}

func reportedEdits(ctx *fixable.Context, edits []*lsproto.TextEdit) []ReportedEdit {
	reported := make([]ReportedEdit, 0, len(edits))
	for _, edit := range edits {
		if edit == nil {
			continue
		}
		reported = append(reported, ReportedEdit{
			Range: ctx.LSPRangeToTextRange(edit.Range),
			Text:  edit.NewText,
		})
	}
	return reported
}

func diagnosticDescription(diagnostic *ast.Diagnostic, ruleName string, adapter DiagnosticAdapter) string {
	return strings.TrimSuffix(adapter.Message(diagnostic), " effect("+ruleName+")")
}

func reportedRelatedInformation(diagnostic *ast.Diagnostic, ruleName string, adapter DiagnosticAdapter) []ReportedRelatedInformation {
	relatedDiagnostics := diagnostic.RelatedInformation()
	if len(relatedDiagnostics) == 0 {
		return nil
	}

	relatedInformation := make([]ReportedRelatedInformation, 0, len(relatedDiagnostics))
	for _, related := range relatedDiagnostics {
		if related == nil || related.File() == nil {
			continue
		}
		relatedInformation = append(relatedInformation, ReportedRelatedInformation{
			FileName:    string(related.File().FileName()),
			Range:       related.Loc(),
			Description: diagnosticDescription(related, ruleName, adapter),
		})
	}
	return relatedInformation
}
