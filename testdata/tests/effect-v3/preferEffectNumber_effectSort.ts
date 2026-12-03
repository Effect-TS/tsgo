// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import { pipe } from "effect"
import * as Arr from "effect/Array"
import * as Num from "effect/Number"
import * as Order from "effect/Order"
import type { Pipeable } from "effect/Pipeable"

// Effect's Order must return -1 | 0 | 1, so a subtraction comparator passed to
// Arr.sort is a type error (TS2769) today: the fix is what makes it compile.
// Effect v3 has no Order.flip: a descending comparator becomes Order.reverse(Num.Order).
declare const values: Array<number>
declare const pipeableValues: Array<number> & Pipeable
declare const words: Array<string>

// MUST TRIGGER (order), fix: Arr.sort(values, Order.reverse(Num.Order))
export const flipped = Arr.sort(values, (left: number, right: number) => right - left)
// MUST TRIGGER (order), fix: Arr.sort(values, Num.Order)
export const ascending = Arr.sort(values, (a: number, b: number) => a - b)
// MUST TRIGGER (order), fix: pipe(values, Arr.sort(Num.Order))
export const piped = pipe(values, Arr.sort((a: number, b: number) => a - b))
// MUST TRIGGER (order), fix: pipeableValues.pipe(Arr.sort(Num.Order))
export const pipeable = pipeableValues.pipe(Arr.sort((a: number, b: number) => a - b))

// MUST NOT TRIGGER: already an Order
export const already = Arr.sort(values, Num.Order)
export const alreadyReversed = Arr.sort(values, Order.reverse(Num.Order))
// MUST NOT TRIGGER: the comparator does not subtract the elements themselves
export const byLength = Arr.sort(words, (a: string, b: string) => a.length - b.length)
