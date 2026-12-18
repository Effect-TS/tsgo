---
"@effect/tsgo": patch
---

Fix a crash (nil pointer dereference) in the `allOfMapToForEach` rule when a data-last `Effect.all` in a pipe follows a bare function reference step, such as `Record.fromEntries`. Shapes like this one are now skipped without a diagnostic:

```ts
pipe(
  names,
  Array.map((name) => [name, Effect.succeed(name.length)] as const),
  Record.fromEntries,
  Effect.all
)
```
