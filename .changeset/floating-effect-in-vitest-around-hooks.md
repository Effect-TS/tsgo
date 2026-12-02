---
"@effect/tsgo": patch
---

Extend `floatingEffectInVitest` (`TS377105`) to check Vitest's `aroundEach` and `aroundAll` lifecycle hooks in both the Go rule and its Rust port.

Example:

```ts
import { Effect } from "effect"
import { aroundAll, aroundEach } from "vitest"

aroundAll(async (runSuite) => {
  await runSuite()
  return Effect.void // now reported as TS377105
})

aroundEach(async (runTest) => {
  await runTest()
  return Effect.void // now reported as TS377105
})
```
