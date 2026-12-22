# Oxlint patches for 1.98.0

`_patches/oxlint/`, patch for patch (same file names), rebased on Oxlint `0c45df6e8cde88bdeaef432ace6b00620420135a` (npm `oxlint@1.98.0`).
`repoctl submodules setup --component oxlint --version 1.98.0` applies this folder instead of `_patches/oxlint/`.
Every change to `_patches/oxlint/` is made here too; `repoctl check` fails when a `_patches/oxlint/` file is missing
here, and when no `components.oxlint` entry of `_packages/tsgo/upstream.json` has this gitHead (delete the folder
with that Oxlint).

The patches are the ones of the 1.97.0 folder (removed with Oxlint 1.97.0), with one hunk rebased.
`002-effect-tsgolint-path.patch` differs from the canonical file because Oxlint 1.96.0 removed `TsGoLintState::new`: the
wrapper `effect_tsgo_find_tsgolint_executable` and the tsrs-mode helpers are added before `impl TsGoLintState`, and only
`try_new` (the one remaining constructor) is switched to the wrapper. `001-effect-plugin.patch` makes the same changes as
the canonical file, with the context of its last hunk (the `tsgolint_rule_matches` import of `tsgolint.rs`'s test module)
rebased: Oxlint 1.98.0 added a `use super::{...}` line before that import.
