---
"@effect/tsgo": patch
---

`missedPipeableOpportunity` no longer reports nested data-first calls when piping them would evaluate a later step's arguments before the earlier steps run. In `Chunk.filterMap(Chunk.filterMap(xs, record), add(seen))`, `add(seen)` runs after the first `filterMap` has called `record`, but `xs.pipe(Chunk.filterMap(record), Chunk.filterMap(add(seen)))` would call it before. Calls and `let` or `var` variables in a later data-first step now end the pipe before that step; literals, function expressions, constants, functions, classes, imports, namespace members and object literals of these still join it:

```ts
// still reported, fixed to option.pipe(Option.flatMap(f), Option.map(g))
Option.map(Option.flatMap(option, f), g)

// not reported: makeG() would run before f
Option.map(Option.flatMap(option, f), makeG())

// reported from the step taking makeG(), which starts the pipe
Option.map(Option.map(Option.flatMap(option, f), makeG()), (s) => s.length)
// fixed to Option.flatMap(option, f).pipe(Option.map(makeG()), Option.map((s) => s.length))
```
