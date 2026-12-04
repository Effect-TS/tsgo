---
"@effect/tsgo": minor
---

Track the `typescript@rc` dist-tag alongside `typescript@latest`, `typescript@beta` and `typescript@next`. `repoctl upstream update` now resolves the rc tag into `upstream.json`, so the TypeScript release candidate compiler (currently `7.1.1-rc`) is built, tested in CI under the `rc` channel, and shipped with the platform packages. Select it with `effect-tsgo tsc@rc`.
