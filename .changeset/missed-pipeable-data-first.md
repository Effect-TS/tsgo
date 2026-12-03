---
"@effect/tsgo": minor
---

`missedPipeableOpportunity` now treats data-first and data-last calls as steps of a nested call chain, not only unary and curried calls.

```ts
Option.map(Option.flatMap(option, f), g)
// now reported, fixes to
option.pipe(Option.flatMap(f), Option.map(g))

Layer.fresh(Layer.effect(Cache, makeCache))
// now reported, fixes to
makeCache.pipe(Layer.effect(Cache), Layer.fresh)
```

`pipeableMinArgCount` now counts every unary, curried, data-first or data-last call that is not already in a pipe, so with `pipeableMinArgCount: 1` a single `Effect.map(e, f)` is also reported as `e.pipe(Effect.map(f))`.

A data-first or data-last call with explicit type arguments is not piped, since the pipe form would drop them, and a data-last call is only piped when its other arguments have no side effects, since the pipe form evaluates its input first.
