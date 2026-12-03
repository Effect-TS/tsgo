// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import * as Num from "effect/Number"

declare const maybeValues: Array<number> | undefined

// MUST TRIGGER (increment) on an optional call
// fix: maybeValues?.map(Num.increment)
// (the call must stay optional: `(maybeValues?.map)(Num.increment)` throws when
// maybeValues is undefined and does not type-check)
export const optionalMap = maybeValues?.map((n) => n + 1)

export const keep = Num.sum(1, 2)
