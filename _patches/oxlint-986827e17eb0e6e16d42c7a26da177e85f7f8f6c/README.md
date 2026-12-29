# Oxlint patches for 1.100.0

`_patches/oxlint/`, patch for patch (same file names), rebased on Oxlint `986827e17eb0e6e16d42c7a26da177e85f7f8f6c` (npm `oxlint@1.100.0`).
`repoctl submodules setup --component oxlint --version 1.100.0` applies this folder instead of `_patches/oxlint/`.
Every change to `_patches/oxlint/` is made here too; `repoctl check` fails when a `_patches/oxlint/` file is missing
here, and when no `components.oxlint` entry of `_packages/tsgo/upstream.json` has this gitHead (delete the folder
with that Oxlint).

The patches are the ones of the 1.99.0 folder (`_patches/oxlint-e1be2edae9940eec6a257c6ba3b77bc958c16376/`), which apply unchanged.
