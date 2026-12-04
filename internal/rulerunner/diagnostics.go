package rulerunner

import (
	"context"
	"fmt"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"slices"

	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/directives"
	"github.com/effect-ts/tsgo/internal/pluginoptions"
	"github.com/effect-ts/tsgo/internal/rule"
	"github.com/effect-ts/tsgo/internal/rules"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	tsdiag "github.com/microsoft/TypeScript/tsc/shim/diagnostics"
	"github.com/microsoft/TypeScript/tsc/shim/scanner"
)

// RuleDiagnostic pairs a diagnostic with its rule for directive processing.
type RuleDiagnostic struct {
	RuleName   string
	Rule       *rule.Rule
	Diagnostic *ast.Diagnostic
}

// MinVisibleSeverity returns the least visible severity that can surface in
// the current execution mode: in CLI (tsc) mode without includeSuggestionsInTsc
// only warnings and errors are printed, so SeverityWarning; everywhere else
// (LSP, tests) every severity surfaces, so SeverityMessage.
func MinVisibleSeverity(effectConfig *etscore.EffectPluginOptions) etscore.Severity {
	if etscore.IsCommandLineMode() && !effectConfig.GetIncludeSuggestionsInTsc() {
		return etscore.SeverityWarning
	}
	return etscore.SeverityMessage
}

// Run executes Effect diagnostics for a source file and returns diagnostics without emitting them.
// minSeverity is the least visible severity the caller can surface (see
// MinVisibleSeverity); rules whose configured severity is below it are skipped
// pre-execution unless a directive in the file references them.
func Run(ctx context.Context, program checker.Program, c *checker.Checker, sf *ast.SourceFile, effectConfig *etscore.EffectPluginOptions, ruleNames []string, minSeverity etscore.Severity) ([]*ast.Diagnostic, error) {
	return PrepareFile(program, sf, effectConfig).Run(ctx, c, ruleNames, minSeverity)
}

// File is the part of Run that depends on the source file and the
// configuration but not on the selected rules. A caller that runs the rules of
// one file in several calls (etsoxlintrunner, one call per rule) prepares it
// once.
type File struct {
	program          checker.Program
	sf               *ast.SourceFile
	effectConfig     *etscore.EffectPluginOptions
	enabled          bool
	EffectiveConfig  *etscore.ResolvedEffectPluginOptions
	resolvedSeverity map[string]etscore.Severity
	effectDirectives []directives.Directive
}

// PrepareFile resolves the configuration of sf and collects its directives.
func PrepareFile(program checker.Program, sf *ast.SourceFile, effectConfig *etscore.EffectPluginOptions) *File {
	file := &File{program: program, sf: sf, effectConfig: effectConfig}
	if sf.IsDeclarationFile || program.IsSourceFileFromExternalLibrary(sf) {
		return file
	}

	if effectConfig == nil {
		return file
	}

	file.EffectiveConfig = pluginoptions.ResolveEffectPluginOptionsForSourceFile(
		effectConfig,
		sf.FileName(),
		program.Options().ConfigFilePath,
		tspath.UseCaseSensitiveFileNames(program),
	)

	file.resolvedSeverity = pluginoptions.ResolveDiagnosticSeverityForFile(
		effectConfig,
		sf.FileName(),
		program.Options().ConfigFilePath,
		tspath.UseCaseSensitiveFileNames(program),
	)

	if !etscore.DiagnosticsEnabled(effectConfig) || file.resolvedSeverity == nil {
		return file
	}
	file.enabled = true
	file.effectDirectives = directives.CollectEffectDirectives(sf.Text())
	return file
}

// Run executes the selected rules on the prepared file (see the package-level Run).
func (f *File) Run(ctx context.Context, c *checker.Checker, ruleNames []string, minSeverity etscore.Severity) ([]*ast.Diagnostic, error) {
	if !f.enabled {
		return nil, nil
	}

	selectedRules, err := selectRules(ruleNames)
	if err != nil {
		return nil, err
	}
	if len(selectedRules) == 0 {
		return nil, nil
	}

	tp := typeparser.NewTypeParser(f.program, c)
	directiveSet := directives.BuildDirectiveSet(f.effectDirectives)

	if directiveSet.IsSkipFile("*") {
		return nil, nil
	}

	allDiagnostics := collectDiagnostics(ctx, f.program, c, tp, f.sf, f.effectConfig, f.EffectiveConfig, f.resolvedSeverity, directiveSet, selectedRules, minSeverity)
	finalDiagnostics := transformDiagnostics(allDiagnostics, f.sf, directiveSet, f.resolvedSeverity, minSeverity)
	finalDiagnostics = append(finalDiagnostics, unusedDirectiveDiagnostics(f.sf, f.effectDirectives, directiveSet, f.resolvedSeverity)...)

	return finalDiagnostics, nil
}

func selectRules(ruleNames []string) ([]*rule.Rule, error) {
	if ruleNames != nil && len(ruleNames) == 0 {
		return nil, nil
	}

	if ruleNames == nil {
		selected := make([]*rule.Rule, 0, len(rules.All))
		for i := range rules.All {
			selected = append(selected, &rules.All[i])
		}
		return selected, nil
	}

	selected := make([]*rule.Rule, 0, len(ruleNames))
	for _, name := range ruleNames {
		idx := slices.IndexFunc(rules.All, func(r rule.Rule) bool { return r.Name == name })
		if idx == -1 {
			return nil, fmt.Errorf("unknown Effect diagnostic rule %q", name)
		}
		selected = append(selected, &rules.All[idx])
	}
	return selected, nil
}

// collectDiagnostics runs all enabled rules and collects their diagnostics.
func collectDiagnostics(
	ctx context.Context,
	program checker.Program,
	c *checker.Checker,
	tp *typeparser.TypeParser,
	sf *ast.SourceFile,
	globalConfig *etscore.EffectPluginOptions,
	options *etscore.ResolvedEffectPluginOptions,
	resolvedSeverity map[string]etscore.Severity,
	directiveSet *directives.DirectiveSet,
	selectedRules []*rule.Rule,
	minSeverity etscore.Severity,
) []*RuleDiagnostic {
	var results []*RuleDiagnostic

	for _, r := range selectedRules {
		configSeverity, configuredExplicitly := severityFromMap(resolvedSeverity, r.Name)
		if !configuredExplicitly {
			configSeverity = r.DefaultSeverity
		}
		if !globalConfig.SkipDisabledOptimization && configSeverity.IsOff() && !directiveSet.HasEnablingDirective(r.Name) {
			continue
		}
		// A rule below the minimum visible severity can only surface if a
		// directive raises it, and it must still run when any directive
		// references it so the directive is marked used for unusedDirective
		// tracking.
		if !globalConfig.SkipDisabledOptimization &&
			!configSeverity.AtLeastAsVisibleAs(minSeverity) &&
			!directiveSet.HasAnyDirectiveForRule(r.Name) {
			continue
		}

		if directiveSet.IsSkipFile(r.Name) {
			continue
		}

		ruleCtx := rule.NewContext(ctx, program, c, tp, sf, options, r.DefaultSeverity)
		diags := r.Run(ruleCtx)

		for _, diag := range diags {
			results = append(results, &RuleDiagnostic{
				RuleName:   r.Name,
				Rule:       r,
				Diagnostic: diag,
			})
		}
	}

	return results
}

func transformDiagnostics(
	diags []*RuleDiagnostic,
	sf *ast.SourceFile,
	directiveSet *directives.DirectiveSet,
	resolvedSeverity map[string]etscore.Severity,
	minSeverity etscore.Severity,
) []*ast.Diagnostic {
	var results []*ast.Diagnostic
	lineMap := sf.ECMALineMap()

	for _, rd := range diags {
		line := scanner.ComputeLineOfPosition(lineMap, rd.Diagnostic.Pos())

		defaultSeverity, configuredExplicitly := severityFromMap(resolvedSeverity, rd.RuleName)
		if !configuredExplicitly {
			defaultSeverity = rd.Rule.DefaultSeverity
		}

		effectiveSeverity := directiveSet.GetEffectiveSeverityAndMarkUsed(
			rd.RuleName,
			line,
			defaultSeverity,
		)

		if effectiveSeverity.IsOff() {
			continue
		}
		if !effectiveSeverity.AtLeastAsVisibleAs(minSeverity) {
			continue
		}

		originalCategory := rd.Diagnostic.Category()
		newCategory := directives.ToCategory(effectiveSeverity)

		if originalCategory != newCategory {
			results = append(results, createTransformedDiagnostic(rd.Diagnostic, newCategory))
		} else {
			results = append(results, rd.Diagnostic)
		}
	}

	return results
}

func createTransformedDiagnostic(original *ast.Diagnostic, newCategory tsdiag.Category) *ast.Diagnostic {
	return ast.NewDiagnosticFromSerialized(
		original.File(),
		core.NewTextRange(original.Pos(), original.End()),
		original.Code(),
		newCategory,
		original.MessageKey(),
		original.MessageArgs(),
		original.MessageChain(),
		original.RelatedInformation(),
		original.ReportsUnnecessary(),
		original.ReportsDeprecated(),
		original.SkippedOnNoEmit(),
	)
}

func unusedDirectiveDiagnostics(sf *ast.SourceFile, allDirectives []directives.Directive, directiveSet *directives.DirectiveSet, resolvedSeverity map[string]etscore.Severity) []*ast.Diagnostic {
	severity, ok := severityFromMap(resolvedSeverity, rule.UnusedDirectiveName)
	if !ok {
		severity = etscore.SeverityWarning
	}
	if severity.IsOff() {
		return nil
	}

	unused := directiveSet.GetUnusedNextLineDirectives(allDirectives)
	if len(unused) == 0 {
		return nil
	}

	diags := make([]*ast.Diagnostic, 0, len(unused))
	for _, d := range unused {
		diags = append(diags, ast.NewDiagnosticFromSerialized(
			sf,
			core.NewTextRange(d.Pos, d.End),
			tsdiag.X_effect_diagnostics_directive_has_no_effect.Code(),
			directives.ToCategory(severity),
			tsdiag.X_effect_diagnostics_directive_has_no_effect.Key(),
			nil,
			nil,
			nil,
			false,
			false,
			false,
		))
	}
	return diags
}

func severityFromMap(resolved map[string]etscore.Severity, ruleName string) (etscore.Severity, bool) {
	if resolved == nil {
		return etscore.SeverityError, false
	}
	severity, ok := resolved[ruleName]
	return severity, ok
}
