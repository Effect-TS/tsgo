---
"@effect/tsgo": patch
---

Preserve relation errors collected prior to `checkSourceFile` so `missingEffectError`, `missingEffectContext`, and `missingLayerContext` diagnostics are not dropped during incremental builds.
