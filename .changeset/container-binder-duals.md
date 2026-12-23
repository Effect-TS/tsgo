---
"@effect/tsgo": minor
---

Recognize duals whose pipeable overload is generic over the container, such as Effect v4's `Array.flatMap`, `Array.map`, `Array.appendAll`, `Chunk.map` and `Chunk.flatMap`, as piping flow steps. Rules built on piping flows now see their data-first calls:

```ts
import { Array, Option } from "effect"

declare const opt: Option.Option<number>
declare const dup: (n: number) => ReadonlyArray<number>

// missedPipeableOpportunity now suggests opt.pipe(Option.toArray, Array.flatMap(dup))
export const result = Array.flatMap(Option.toArray(opt), dup)
```

The two overloads pair only when the pipeable one, instantiated with the data-first parameter types, has exactly the data-first parameters and result. `missedPipeableOpportunity` does not report a call such as `Array.flatMap(nonEmpty, (n) => [n])`, whose pipe form would no longer return a non-empty array. `missingPipeableSignature` accepts these pipeable overloads.
