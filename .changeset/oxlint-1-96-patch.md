---
"@effect/tsgo": patch
---

Fix the Oxlint 1.96.0 build: Oxlint 1.96.0 removed `TsGoLintState::new`, so `_patches/oxlint/002-effect-tsgolint-path.patch` no longer applied. The 1.96.0 commit now gets its own `_patches/oxlint-<gitHead>/` folder (the same patches rebased on it), applied instead of `_patches/oxlint/`, as `_patches/tsrs-<gitHead>/` already works for tsrs. `repoctl check` enforces that such a folder mirrors every `_patches/oxlint/` file and names a recorded Oxlint commit.
