package effecttest

import (
	"context"
	"fmt"
	"testing"
	"testing/fstest"

	_ "github.com/effect-ts/tsgo/etscheckerhooks"
	"github.com/effect-ts/tsgo/etscore"
	"github.com/effect-ts/tsgo/internal/bundledeffect"
	"github.com/effect-ts/tsgo/internal/typeparser"
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/bundled"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tsoptions"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/microsoft/TypeScript/tsc/shim/vfs/vfstest"
)

func TestRelationErrorsPreservedWhenCheckedBeforeCheckSourceFile(t *testing.T) {
	t.Parallel()
	AcquireProgram()
	defer ReleaseProgram()

	currentDirectory := "/.src"
	testfs := make(map[string]any)
	if err := bundledeffect.MountEffect(bundledeffect.EffectV4, testfs); err != nil {
		t.Fatal(err)
	}

	sourcePath := "/.src/repro.ts"
	testfs[sourcePath] = &fstest.MapFile{
		Data: []byte(`import { Context, Effect, Layer } from "effect"

class Foo extends Context.Service<Foo, number>()("Foo") {}
class Bar extends Context.Service<Bar, string>()("Bar") {}
declare function sinkEffect<A>(e: Effect.Effect<A, never, never>): A
declare function sinkLayer<A>(l: Layer.Layer<A, never, never>): A
declare const failEff: Effect.Effect<void, "Boom", never>
declare const ctxEff: Effect.Effect<void, never, Bar>
declare const lyrNeedFoo: Layer.Layer<Bar, never, Foo>

export const err = sinkEffect(failEff)
export const ctx = sinkEffect(ctxEff)
export const lyr = sinkLayer(lyrNeedFoo)
`),
	}

	fs := bundled.WrapFS(vfstest.FromMap(testfs, tspath.CaseSensitive))
	compilerOptions := &core.CompilerOptions{
		Strict:                       core.TSTrue,
		NoEmit:                       core.TSTrue,
		NewLine:                      core.NewLineKindLF,
		SkipDefaultLibCheck:          core.TSTrue,
		SkipLibCheck:                 core.TSTrue,
		NoErrorTruncation:            core.TSTrue,
		Target:                       core.ScriptTargetESNext,
		Module:                       core.ModuleKindNodeNext,
		ModuleResolution:             core.ModuleResolutionKindNodeNext,
		ESModuleInterop:              core.TSTrue,
		AllowSyntheticDefaultImports: core.TSTrue,
		Effect: &etscore.EffectPluginOptions{
			Diagnostics:        true,
			DiagnosticSeverity: map[string]etscore.Severity{},
		},
	}

	host := &cachingCompilerHost{
		CompilerHost: compiler.NewCompilerHost(fs, bundled.LibPath(), nil, nil, nil),
		version:      bundledeffect.EffectV4,
	}

	programConfig := tsoptions.NewParsedCommandLine(
		compilerOptions,
		[]tspath.RootedFilePath{tspath.RootedFilePath(sourcePath)},
		nil,
		tspath.RootedDirectoryPath(currentDirectory),
		tspath.CaseSensitive,
	)
	program, err := compiler.NewProgram(context.Background(), compiler.ProgramOptions{
		Config:         programConfig,
		Host:           host,
		SingleThreaded: core.TSTrue,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	sourceFile := program.GetSourceFile(tspath.RootedFilePath(sourcePath))
	if sourceFile == nil {
		t.Fatalf("expected source file %s", sourcePath)
	}

	// Incremental builds compute the file's .d.ts signature on the same Checker before
	// checkSourceFile runs, evaluating and caching unannotated exported call expressions.
	// Resolving the type of each exported declaration does the same, on every TypeScript version.
	c, done := program.GetTypeChecker(ctx)
	tp := typeparser.NewTypeParser(program, c)
	for _, statement := range sourceFile.Statements.Nodes {
		if !ast.IsVariableStatement(statement) {
			continue
		}
		for _, declaration := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
			_ = tp.GetTypeAtLocation(declaration.Name())
		}
	}
	done()

	for request := range 2 {
		diags := program.GetSemanticDiagnostics(ctx, sourceFile)
		counts := make(map[int32]int)
		var formatted []string
		for _, diag := range diags {
			counts[diag.Code()]++
			formatted = append(formatted, fmt.Sprintf("TS%d: %s", diag.Code(), diag.String()))
		}
		if counts[2345] != 3 || counts[377003] != 1 || counts[377004] != 1 || counts[377034] != 1 {
			t.Fatalf("request %d: expected 3x TS2345 and 1x each of TS377003, TS377004, TS377034; got counts=%v diags=%v", request, counts, formatted)
		}
	}
}
