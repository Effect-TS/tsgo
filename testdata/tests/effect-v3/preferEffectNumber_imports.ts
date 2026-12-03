// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import { Effect } from "effect"

// Effect v3 has no Order.flip: a descending comparator becomes Order.reverse(Num.Order).
declare const value: number
declare const count: number
declare const total: number
declare const values: Array<number>

// No effect/Number, effect/Option or effect/Order namespace is imported here:
// the fix adds each missing namespace import, one import per namespace, in the same fix.

// MUST TRIGGER (clamp), fix adds `import * as Num from "effect/Number"`:
// Num.clamp(value, { minimum: 0, maximum: 10 })
export const clamped = Math.min(10, Math.max(0, value))

// MUST TRIGGER (divide), fix adds `import * as Num from "effect/Number"` and
// `import * as Opt from "effect/Option"`:
// Opt.getOrElse(Num.divide(total, count), () => 0)
export const average = count === 0 ? 0 : total / count

// MUST TRIGGER (order), fix adds `import * as Num from "effect/Number"` and
// `import * as Order from "effect/Order"`:
// values.toSorted(Order.reverse(Num.Order))
export const descending = values.toSorted((a, b) => b - a)

export const program = Effect.succeed(clamped)
