# tsrs patches for 7.1.0-rc.5

`_patches/tsrs/`, patch for patch (same file names), rebased on tsrs `d21941b72c79618cb334bf415e1ea96dcbde72e4` (npm `tsrs@7.1.0-rc.5`).
`repoctl submodules setup --component tsrs --version 7.1.0-rc.5` applies this folder instead of `_patches/tsrs/`.
Every change to `_patches/tsrs/` is made here too; `repoctl check` fails when a `_patches/tsrs/` file is missing
here, and when no `components.tsrs` entry of `_packages/tsgo/upstream.json` has this gitHead (delete the folder
with that tsrs).

The patches are the ones `_patches/tsrs/` held before the bump to tsrs 7.1.0. Two differ from the canonical files:
`021-core-version-suffix.patch` keeps rc.5's default version (`7.1.1-rc`) as context, and
`150-tsrs-visibility.patch` makes `SymbolArenaLinkStore::try_get` public on rc.5's dedicated
`impl SymbolArenaLinkStore<V>` (7.1.0 turned that type into an alias of `SplitIdStore<Symbol, IdLinkStore<V>>`).
