# Oxlint patches for 1.99.0

`_patches/oxlint/`, patch for patch (same file names), rebased on Oxlint `e1be2edae9940eec6a257c6ba3b77bc958c16376` (npm `oxlint@1.99.0`).
`repoctl submodules setup --component oxlint --version 1.99.0` applies this folder instead of `_patches/oxlint/`.
Every change to `_patches/oxlint/` is made here too; `repoctl check` fails when a `_patches/oxlint/` file is missing
here, and when no `components.oxlint` entry of `_packages/tsgo/upstream.json` has this gitHead (delete the folder
with that Oxlint).

The patches are the ones of the 1.98.0 folder (`_patches/oxlint-0c45df6e8cde88bdeaef432ace6b00620420135a/`), which apply unchanged.
