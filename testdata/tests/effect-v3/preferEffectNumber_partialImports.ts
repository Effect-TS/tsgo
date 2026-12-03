// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import * as Num from "effect/Number"

declare const count: number
declare const total: number

// effect/Number is already imported as Num: the fix adds only
// `import * as Opt from "effect/Option"` and reuses Num.

// MUST TRIGGER (divide), fix: Opt.getOrElse(Num.divide(total, count), () => 0)
export const average = count === 0 ? 0 : total / count

export const sum = Num.sum(total, count)
