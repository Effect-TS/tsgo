---
"@effect/tsgo": patch
---

`flatMapMapToZipWith` now reports only when the inner effect is a constant that already exists before the `Effect.flatMap` callback runs, such as a `const` declared earlier or a `const` exported by a declaration file. `Effect.zipWith` builds the inner effect when the program is built, while the callback builds it only after the outer effect has run, so the suggested rewrite could change the result when the inner effect is a call, a mutable binding or a pipe with earlier steps. Previously those cases were reported without a quick fix; now the rule stays silent.

```ts
let state = 0
const advance = Effect.sync(() => ++state)

// No longer reported: Effect.succeed(state) reads `state` after `advance` runs.
advance.pipe(Effect.flatMap((value) => Effect.succeed(state).pipe(Effect.map((snapshot) => value + snapshot))))

// Still reported, with the Effect.zipWith quick fix.
const other = Effect.succeed(1)
advance.pipe(Effect.flatMap((value) => other.pipe(Effect.map((n) => value + n))))
```
