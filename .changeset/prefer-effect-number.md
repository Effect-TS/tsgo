---
"@effect/tsgo": minor
---

Add the `preferEffectNumber` diagnostic (group `effectNative`, off by default). It reports hand-written numeric code that has a direct `effect/Number` equivalent: clamps, rounding to N digits, sums and products, increment and decrement callbacks, subtraction comparators, range checks and zero-checked divisions. It also reports `n => n++` callbacks, `Math.max(...values)` and `Number()`/`parseFloat` results checked with `isNaN`.

```ts
// before
const percent = Math.min(100, Math.max(0, value))
const total = values.reduce((a, b) => a + b, 0)
const average = count === 0 ? 0 : total / count

// after the quick fix
const percent = Num.clamp(value, { minimum: 0, maximum: 100 })
const total = Num.sumAll(values)
const average = Opt.getOrElse(Num.divide(total, count), () => 0)
```

A rewrite that keeps the behavior is a quick fix that adds any missing `import * as Num from "effect/Number"` (and `Opt`, `Order`) import. A rewrite that may change it (a NaN minimum in a range check, a product with 0 and NaN, reordered effectful operands, untyped or JavaScript operands) is offered as a suggestion whose title says why. Cases whose rewrite would run an effectful operand a different number of times, lose a comment, or cannot tell the clamped value from its bounds get no quick fix.

Piping flows now also recognize `Array.sort(values, order)` as a data-first step, and Effect v4 duals typed as an intersection of function types, such as `Ref.update(ref, f)`.
