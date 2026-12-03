// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import * as Num from "effect/Number"

declare const percent: number
export const native = Math.min(100, Math.max(0, percent))
export const preferred = Num.clamp(percent, { minimum: 0, maximum: 100 })
