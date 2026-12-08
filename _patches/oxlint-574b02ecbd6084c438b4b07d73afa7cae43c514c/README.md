# Oxlint patches for 1.97.0

`_patches/oxlint/`, patch for patch (same file names), rebased on Oxlint `574b02ecbd6084c438b4b07d73afa7cae43c514c` (npm `oxlint@1.97.0`).
`repoctl submodules setup --component oxlint --version 1.97.0` applies this folder instead of `_patches/oxlint/`.
Every change to `_patches/oxlint/` is made here too; `repoctl check` fails when a `_patches/oxlint/` file is missing
here, and when no `components.oxlint` entry of `_packages/tsgo/upstream.json` has this gitHead (delete the folder
with that Oxlint).

The patches are the ones of the 1.96.0 folder (`_patches/oxlint-0601085d91bc88dc2427cac98de5947d074a9ca7/`), which
apply unchanged: `001-effect-plugin.patch` is the canonical file unchanged. `002-effect-tsgolint-path.patch` differs
because Oxlint 1.96.0 removed `TsGoLintState::new`: the wrapper `effect_tsgo_find_tsgolint_executable` and the
tsrs-mode helpers are added before `impl TsGoLintState`, and only `try_new` (the one remaining constructor) is switched
to the wrapper.
