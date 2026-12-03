// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import * as Num from "effect/Number"
import * as Opt from "effect/Option"

declare const values: Array<number>

// A match nested inside another match keeps its own quick fix: each diagnostic
// gets the action of the match it was reported for.

// MUST TRIGGER (divide), report only: the dividend is a call, which the native
// code runs only when the divisor is not 0
// MUST TRIGGER (sumAll) on the reduce, fix: values.length === 0 ? 0 : Num.sumAll(values) / values.length
export const average = values.length === 0 ? 0 : values.reduce((a, b) => a + b, 0) / values.length

// MUST TRIGGER (round), fix: Num.round(values.reduce((a, b) => a + b, 0), 2)
// MUST TRIGGER (sumAll) on the reduce, fix: Math.round(Num.sumAll(values) * 100) / 100
export const roundedSum = Math.round(values.reduce((a, b) => a + b, 0) * 100) / 100

export const keep = [Num.sum(1, 2), Opt.none()]
