# tsrs patches for 7.1.0-beta.tsrs7

`_patches/tsrs/`, patch for patch (same file names), rebased on tsrs `01c2f95b5dae841cd39be5257d92fbb9d3b3562e`
(npm `tsrs@7.1.0-beta.tsrs7`, the tsrs a vite-plus runtime pins). `repoctl submodules setup --component tsrs --version
7.1.0-beta.tsrs7` applies this folder instead of `_patches/tsrs/`. Every change to `_patches/tsrs/` is made here too;
`repoctl check` fails when a `_patches/tsrs/` file is missing here, and when no `components.tsrs` entry of
`_packages/tsgo/upstream.json` has this gitHead (delete the folder with that tsrs).

These are the `_patches/tsrs/` patches as they were before the bump to tsrs 7.1.0-rc.1, which changed the context of
001, 009, 015, 021, 022 and 150. 150 also adds `Checker::get_members` (tsrs-only), which tsrs 7.1.0-rc.1 has for its
lazy member layouts: this tsrs has no layouts, so it returns the resolved member table.
