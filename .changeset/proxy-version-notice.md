---
"@effect/tsgo": minor
---

`effect-tsgo tsc` and `effect-tsgo tsrs` now say on stderr when they run another version than the installed one. When the installed `typescript` (>= 7) or `tsrs` has no packaged build in this release, they fall back to the latest supported version, which until now happened silently:

```
effect-tsgo tsrs: Installed tsrs version 7.1.0-rc.2 has no build in @effect/tsgo version <version>; running 7.1.0-rc.3 instead. Supported versions: 7.1.0-beta.tsrs7, 7.1.0-rc.1, 7.1.0-rc.3.
```

`--tsrs-lint` without a version prints the same notice, prefixed `effect-tsgo oxlint:` or `effect-tsgo vp:`, when it picks the tsrs build for Oxlint. Nothing changes when the installed version is supported or a version is requested. The line is written straight to file descriptor 2, so piped stdio stays blocking for the tool.
