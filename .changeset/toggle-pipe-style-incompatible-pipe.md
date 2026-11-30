---
"@effect/tsgo": patch
---

The `togglePipeStyle` refactor no longer offers "Rewrite as X.pipe(Y, Z, ...)" when the subject's `pipe` method does not take the piped functions, such as a Node.js `Readable` stream. It is offered only when some call signature of the subject's `pipe` accepts one function argument per piped step, the same check `missedPipeableOpportunity` uses:

```ts
import { Readable } from "node:stream"
import { identity, pipe } from "effect/Function"
import * as Option from "effect/Option"

declare const stream: Readable

// before: offered, and produced `stream.pipe(identity, Option.some)`, which does not compile
// after: not offered
pipe(stream, identity, Option.some)
```
