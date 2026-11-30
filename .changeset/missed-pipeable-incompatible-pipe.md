---
"@effect/tsgo": patch
---

`missedPipeableOpportunity` no longer suggests `.pipe(...)` on values whose `pipe` method does not take functions, such as a Node.js `Readable` stream. A receiver is now reported only when some call signature of its `pipe` accepts one function argument per step of the suggested pipe:

```ts
import { Readable } from "node:stream"
import { identity } from "effect/Function"
import * as Option from "effect/Option"

declare const stream: Readable

// before: reported, and the quick fix produced `stream.pipe(identity, Option.some)`, which does not compile
// after: not reported
Option.some(identity(stream))
```
