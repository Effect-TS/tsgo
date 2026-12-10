# tsrs patches for 7.1.0-rc.1

`_patches/tsrs/`, patch for patch (same file names), rebased on tsrs `5132f4ea1fa84d7c40b3321047634847a26983d2`
(npm `tsrs@7.1.0-rc.1`, the tsrs a vite-plus runtime pins). `repoctl submodules setup --component tsrs --version
7.1.0-rc.1` applies this folder instead of `_patches/tsrs/`. Every change to `_patches/tsrs/` is made here too;
`repoctl check` fails when a `_patches/tsrs/` file is missing here, and when no `components.tsrs` entry of
`_packages/tsgo/upstream.json` has this gitHead (delete the folder with that tsrs).

These are the `_patches/tsrs/` patches as they were before the bump to tsrs 7.1.0-rc.3, which re-wrapped the
`pub use rename::{...}` re-export in `crates/tsrs_ls/src/lib.rs` and so changed the context of 012, 015 and 024.
