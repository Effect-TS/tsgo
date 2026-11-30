---
"@effect/tsgo": patch
---

Keep comments when the `missedPipeableOpportunity` quick fix rewrites nested calls into `.pipe(...)`. Previously every comment inside the rewritten expression was deleted.

```ts
export const direct = identity(
  // Keep this reason with the inner call.
  identity(source)
)
```

now becomes

```ts
export const direct = source.pipe(
// Keep this reason with the inner call.
identity, identity)
```
