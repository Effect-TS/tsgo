#![expect(clippy::unreadable_literal, reason = "diagnostic codes are written as in the Go test")]

use rustc_hash::FxHashMap;
use std::sync::Arc;

use ets_bundledeffect::EffectVersion;
use ets_etscore::EffectPluginOptions;
use ets_go::testing::on_checker_stack;
use ets_shim::ast;
use ets_shim::compiler::{CompilerHost, ProgramOptions, ProgramRegions};
use ets_shim::core::arena::Region;
use ets_shim::core::context::Context;
use ets_shim::core::tspath::ComparePathsOptions;
use ets_shim::core::{
    CompilerOptions, ModuleKind, ModuleResolutionKind, NewLineKind, P, ScriptTarget, Tristate,
};
use ets_shim::vfs::vfstest::MapFile;
use ets_shim::vfs::{FS, bundled, vfstest};

use crate::*;

// go test: internal/effecttest/relation_errors_before_check_source_file_test.go:22 TestRelationErrorsPreservedWhenCheckedBeforeCheckSourceFile d459bf83e436022a
//
// Rust: registers Effect hooks first (Go's blank import of `etscheckerhooks`) and frees the program
// and scratch region at the end (Go: the GC).
#[test]
fn test_relation_errors_preserved_when_checked_before_check_source_file() {
    on_checker_stack(|| {
        ets_go::testing::run(|t| {
            t.parallel();
            init_hooks();
            acquire_program();
            let _release = ReleaseProgramOnDrop;

            let current_directory = "/.src";
            let mut testfs = ets_bundledeffect::TestFS::default();
            if let Err(err) = ets_bundledeffect::mount_effect(EffectVersion::V4, &mut testfs) {
                t.fatal(err.to_string());
            }

            let source_path = "/.src/repro.ts";
            testfs.insert(
                source_path.to_string(),
                MapFile::from(
                    r#"import { Context, Effect, Layer } from "effect"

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
"#,
                ),
            );

            // Rust-only: what the case allocates outside the program goes to this region (see `run_effect_test`).
            let region = Region::new_scratch(1 << 20);
            let region_scope = region.enter();

            let fs = vfstest::from_map(testfs, true);
            let fs: Arc<dyn FS> = Arc::new(bundled::wrap_fs(fs));

            let compiler_options = P::new(CompilerOptions {
                strict: Tristate::True,
                no_emit: Tristate::True,
                new_line: NewLineKind::LF,
                skip_default_lib_check: Tristate::True,
                skip_lib_check: Tristate::True,
                no_error_truncation: Tristate::True,
                target: ScriptTarget::ES_NEXT,
                module: ModuleKind::NODE_NEXT,
                module_resolution: ModuleResolutionKind::NODE_NEXT,
                es_module_interop: Tristate::True,
                allow_synthetic_default_imports: Tristate::True,
                effect: Some(Arc::new(EffectPluginOptions {
                    diagnostics: true,
                    diagnostic_severity: Some(FxHashMap::default()),
                    ..Default::default()
                }))
                .into(),
                ..CompilerOptions::default()
            });

            let host: Arc<dyn CompilerHost> = Arc::new(CachingCompilerHost {
                compiler_host: ets_shim::compiler::new_compiler_host(
                    current_directory,
                    fs,
                    &bundled::lib_path(),
                    None,
                    None,
                    None,
                ),
                version: EffectVersion::V4,
            });

            let program_config = ets_shim::tsoptions::new_parsed_command_line(
                compiler_options,
                vec![source_path.to_string()],
                Vec::new(),
                ComparePathsOptions {
                    use_case_sensitive_file_names: true,
                    current_directory: current_directory.to_string(),
                },
            );
            let mut program_options = ProgramOptions::new(P::new(program_config), host);
            program_options.single_threaded = Tristate::True;
            // Rust-only: regions freed with the program (see `run_effect_test`).
            program_options.checker_regions = true;
            program_options.checker_diagnostic_regions = true;
            let loader_regions = Arc::new(ProgramRegions::default());
            program_options.regions = Some(Arc::clone(&loader_regions));
            let program = ets_shim::compiler::new_program(&Context::background(), program_options)
                .unwrap_or_else(|err| panic!("{err}"));

            let ctx = Context::background();
            let Some(source_file) = program.get_source_file(source_path) else {
                t.fatal(format!("expected source file {source_path}"));
            };

            // Incremental builds compute the file's .d.ts signature on the same Checker before
            // checkSourceFile runs, evaluating and caching unannotated exported call expressions.
            // Resolving the type of each exported declaration does the same, on every TypeScript version.
            let mut c = program.get_type_checker(&ctx);
            let mut tp = ets_typeparser::new_type_parser(program, &mut c);
            for &statement in source_file.statements().nodes() {
                if !ast::is_variable_statement(statement) {
                    continue;
                }
                let declaration_list = statement.as_variable_statement().declaration_list();
                for &declaration in
                    declaration_list.as_variable_declaration_list().declarations().nodes()
                {
                    let name = declaration.name().expect("a variable declaration has a name");
                    let _ = tp.get_type_at_location(name);
                }
            }
            drop(tp);
            drop(c);

            for request in 0..2 {
                let diags = program.get_semantic_diagnostics(&ctx, Some(source_file));
                let mut counts: FxHashMap<i32, usize> = FxHashMap::default();
                let mut formatted = Vec::with_capacity(diags.len());
                for diag in &diags {
                    *counts.entry(diag.code()).or_insert(0) += 1;
                    formatted.push(format!("TS{}: {}", diag.code(), diag.localize()));
                }
                if counts.get(&2345).copied().unwrap_or(0) != 3
                    || counts.get(&377003).copied().unwrap_or(0) != 1
                    || counts.get(&377004).copied().unwrap_or(0) != 1
                    || counts.get(&377034).copied().unwrap_or(0) != 1
                {
                    drop(diags);
                    drop(region_scope);
                    // SAFETY: nothing read from the program outlives this call.
                    unsafe { release_test_program(program, loader_regions, region) };
                    t.fatal(format!(
                        "request {request}: expected 3x TS2345 and 1x each of TS377003, TS377004, TS377034; got counts={counts:?} diags={formatted:?}"
                    ));
                }
            }

            drop(region_scope);
            // SAFETY: nothing read from the program outlives this call.
            unsafe { release_test_program(program, loader_regions, region) };
        });
    });
}
