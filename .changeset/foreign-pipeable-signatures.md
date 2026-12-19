---
"@effect/tsgo": patch
---

`missingPipeableSignature` no longer reports a call signature that another file declares, unless the rule treats the export as a local implementation: a variable or an inline default export whose expression is an arrow function, a function expression or a call of `dual`. Parentheses, `as`, `satisfies` and `!` around the expression or the `dual` callee are skipped. A signature that another file declares still takes part in the pairing of data-first and pipeable overloads.

```ts
import * as Schema from "effect/Schema"
import * as Html from "effect/ui/html/Html"
import type { Callable } from "./factory.js" // interface Callable { (first: string, second: number): string }
import { make } from "./factory.js" // declare const make: () => Callable

// was reported with the component call signature that `effect/ui` declares, and is no longer reported
export const Hello = Html.component({
  name: "Hello",
  props: Schema.Struct({ name: Schema.String }),
  model: Schema.Null,
  message: Schema.Never
}).make({
  init: () => null,
  update: {},
  view: (h) => h.p.children(h.props.name)
})

// no longer reported: `factory.ts` declares the signature, and the initializer is another call
export const fromFactory = make()

// still reported: the initializer is an arrow function
export const times: Callable = (first, second) => first.repeat(second)
```
