# Oxlint patches

Store Effect-owned patches against the Oxlint revision recorded in
`_packages/tsgo/upstream.json` here. `repoctl submodules setup --component oxlint --version <version>`
applies `*.patch` files in bytewise filename order.

`001-effect-plugin.patch` registers the built-in Effect tsgo plugin and preserves
qualified `effecttsgo/*` rule identities across the tsgolint protocol. It resolves a
diagnostic's severity by swapping only upstream's rule-name comparison for `tsgolint_rule_matches`
and never reads the element of `ResolvedLinterState::rules` (an `AllowWarnDeny` up to Oxlint 1.93,
a `RuleConfig` from 1.94), so the same patch applies and compiles on every Oxlint version in the matrix.

`002-effect-tsgolint-path.patch` makes the binding run the tsgolint named by
`EFFECT_TSGO_TSGOLINT_PATH` before `OXLINT_TSGOLINT_PATH`: the `effect-tsgo oxlint`
and `effect-tsgo vp` proxies set it, and vite-plus overwrites `OXLINT_TSGOLINT_PATH`
with the stock tsgolint for the Oxlint process it starts. With `EFFECT_TSGO_TSGOLINT_MODE=tsrs`
(set by `effect-tsgo --tsrs-lint oxlint|vp`), the binary of `EFFECT_TSGO_TSGOLINT_PATH` is the
packaged tsrs, which the binding runs as `tsrs --lint headless ...`; the Go profiling variables
(`OXLINT_TSGOLINT_TRACE`, `_CPU`, `_HEAP`, `_ALLOCS`) are rejected in that mode.
The lookup is a wrapper (`effect_tsgo_find_tsgolint_executable`) used by the two `TsGoLintState`
constructors, so the patch never edits upstream's `try_find_tsgolint_executable`, which changes between
Oxlint releases (1.92 added `tsrs-lint` discovery): one patch applies to every Oxlint version in the
compatibility matrix.

An Oxlint release these patches no longer fit gets a `_patches/oxlint-<gitHead>/` folder (the gitHead of its
`components.oxlint` entry): the same patch files rebased on that commit, applied instead of `_patches/oxlint/` when
that commit is set up, as for `_patches/tsrs-<gitHead>/`. `repoctl check` fails when such a folder lacks a patch file of
`_patches/oxlint/` or names no recorded Oxlint commit. Oxlint 1.96.0 removed `TsGoLintState::new`, so it and every later release in the matrix (1.98.0, 1.99.0, 1.100.0) have one.
