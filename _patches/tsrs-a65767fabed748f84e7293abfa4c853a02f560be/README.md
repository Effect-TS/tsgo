# tsrs patches for 7.1.0

`_patches/tsrs/`, patch for patch (same file names), rebased on tsrs `a65767fabed748f84e7293abfa4c853a02f560be` (npm `tsrs@7.1.0`).
`repoctl submodules setup --component tsrs --version 7.1.0` applies this folder instead of `_patches/tsrs/`.
Every change to `_patches/tsrs/` is made here too; `repoctl check` fails when a `_patches/tsrs/` file is missing
here, and when no `components.tsrs` entry of `_packages/tsgo/upstream.json` has this gitHead (delete the folder
with that tsrs).

The patches are the ones `_patches/tsrs/` held before the bump to tsrs 7.1.1. Four differ from the canonical files, in
context only: `001-cmd-tsgo-main.patch`, `002-checker-checker.patch`, `131-checker-rules-batch1-visibility.patch` and
`160-bolt-extra-workload.patch`.
