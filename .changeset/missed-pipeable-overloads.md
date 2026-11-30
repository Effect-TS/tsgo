---
"@effect/tsgo": patch
---

`missedPipeableOpportunity` no longer suggests passing an overloaded function point-free to `.pipe`. A direct call picks the overload that fits its argument, but in the pipe form the function is passed as a value and TypeScript infers from its last overload, so the suggested fix could fail to type-check or widen the result. A call to an overloaded function (or a dual such as `Graph.topo`) with no arguments of its own now ends the pipeable run. The calls before it are still reported, and curried calls such as `Effect.map(f)(self)` are unaffected:

```ts
import { Schema } from "effect"

declare const schema: Schema.Schema<number>
declare function withTitle<A>(schema: Schema.Schema<A>): Schema.Schema<A>
declare function jsonOf<A>(schema: Schema.Schema<A>): Schema.Schema<A>
declare function jsonOf(options: { readonly space: number }): Schema.Schema<unknown>

// before: reported, and the fix produced `schema.pipe(withTitle, jsonOf)`, which does not compile
// after: not reported
export const direct = jsonOf(withTitle(schema))

// reported on the run before the overloaded call: `jsonOf(schema.pipe(withTitle, withTitle))`
export const before = jsonOf(withTitle(withTitle(schema)))
```
