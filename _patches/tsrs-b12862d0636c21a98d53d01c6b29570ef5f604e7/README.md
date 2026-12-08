# tsrs patches for 7.1.0-beta.tsrs2

`_patches/tsrs/`, patch for patch (same file names), rebased on tsrs `b12862d0636c21a98d53d01c6b29570ef5f604e7`
(npm `tsrs@7.1.0-beta.tsrs2`, the tsrs vite-plus 1.7.0 pins). `repoctl submodules setup --component tsrs --version
7.1.0-beta.tsrs2` applies this folder instead of `_patches/tsrs/`. Every change to `_patches/tsrs/` is made here too;
`repoctl check` fails when a `_patches/tsrs/` file is missing here, and when no `components.tsrs` entry of
`_packages/tsgo/upstream.json` has this gitHead (delete the folder with that tsrs).

`180-lint-type-check-severity.patch` is only here: it backports oxc-project/tsrs#959, which tsrs 7.1.0-beta.tsrs3
carries and this commit lacks.

150 also adds `Checker::get_members` (tsrs-only), which tsrs 7.1.0-rc.1 has for its lazy member layouts: this tsrs
has no layouts, so it returns the resolved member table.
