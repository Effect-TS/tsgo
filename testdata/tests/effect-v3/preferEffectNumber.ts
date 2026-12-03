// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import { Effect, pipe, Ref } from "effect"
import * as Arr from "effect/Array"
import * as Num from "effect/Number"
import * as Opt from "effect/Option"
import * as Order from "effect/Order"
import type { Pipeable } from "effect/Pipeable"

// Effect v3 has no Order.flip: a descending comparator becomes Order.reverse(Num.Order).
declare const value: number
declare const values: Array<number>
declare const pipeableValues: Array<number> & Pipeable
declare const words: Array<string>
declare const bigs: Array<bigint>
// names are untyped: their elements may be numeric strings or bigints
declare const names: Array<any>
declare const anyValue: any
declare const lower: number
declare const upper: number
declare const lo: number
declare const hi: number
declare const lowerBound: number
declare const upperBound: number
declare const other: number
declare const digits: number
declare const score: number
declare const count: number
declare const total: number
declare const fallback: number
declare const input: string
declare const char: string
declare const day: { date: Date }
declare const from: Date
declare const to: Date
declare const counter: Ref.Ref<number>
declare function next(): number
declare function limit(): number
declare function fallbackAsync(): Promise<number>

// ============================================================================
// MUST TRIGGER, with a fix (the rewrite keeps the behavior).
// A fix adds `import * as Num from "effect/Number"` / `import * as Opt from "effect/Option"`
// / `import * as Order from "effect/Order"` when missing (see preferEffectNumber_imports.ts).
// ============================================================================

// Clamp subject criterion: in the inner Math.min/Math.max (or Num.min/Num.max)
// call, exactly one operand must be a bound and the other is the subject. A bound
// is a numeric literal (optionally with unary minus) or an identifier whose
// camelCase words include (case-insensitive) one of: lo, hi, low, high, lower,
// upper, min, max, minimum, maximum, limit, bound. If both or neither inner
// operand is a bound, the subject is ambiguous: report only (no fix, no
// suggestion). value/other -> neither -> report only; value/hi, value/lower,
// lo/value -> fix.
// MUST TRIGGER (clamp): Math.min/Math.max nested, bounds on either side
// fix: Num.clamp(value, { minimum: 0, maximum: 10 })
export const clamp1 = Math.min(10, Math.max(0, value))
// fix: Num.clamp(value, { minimum: 0, maximum: 10 })
export const clamp2 = Math.max(0, Math.min(value, 10))
// fix: Num.clamp(value, { minimum: -1, maximum: 1 })
export const clamp3 = Math.min(Math.max(-1, value), 1)
// fix: Num.clamp(value, { minimum: lower, maximum: upper })
export const clamp4 = Math.min(Math.max(value, lower), upper)
// fix: Num.clamp(value, { minimum: lo, maximum: hi })
export const clamp5 = Math.min(hi, Math.max(lo, value))
// a single effectful operand keeps its evaluation order
// fix: Num.clamp(next(), { minimum: 0, maximum: 10 })
export const clamp6 = Math.min(10, Math.max(0, next()))
// fix: Num.clamp(value, { minimum: 0, maximum: hi })
export const clamp7 = Math.max(0, Math.min(value, hi))
// fix: Num.clamp(value, { minimum: lo, maximum: hi })
export const clamp8 = Math.max(lo, Math.min(hi, value))
// MUST TRIGGER (clamp): Num.min/Num.max nested (data-first)
// fix: Num.clamp(value, { minimum: 0, maximum: 10 })
export const clamp9 = Num.min(10, Num.max(0, value))
// fix: Num.clamp(value, { minimum: lower, maximum: upper })
export const clamp10 = Num.max(lower, Num.min(value, upper))

// MUST TRIGGER (round): Math.round(x * 10^n) / 10^n
// fix: Num.round(value, 2)
export const round1 = Math.round(value * 100) / 100
// fix: Num.round(value, 3)
export const round2 = Math.round(1e3 * value) / 1000
// fix: Num.round(value, digits)
export const round3 = Math.round(value * 10 ** digits) / 10 ** digits
// fix: Num.round(next(), 2)
export const round4 = Math.round(next() * Math.pow(10, 2)) / Math.pow(10, 2)

// MUST TRIGGER (sumAll): reduce with + and the 0 start
// fix: Num.sumAll(values)
export const sum1 = values.reduce((a, b) => a + b, 0)
// fix: Num.sumAll(values)
export const sum2 = values.reduce((total, n) => {
  return n + total
}, 0)
// fix: Num.sumAll(values)
export const sum3 = values.reduce(Num.sum, 0)
// fix: Num.sumAll(values)
export const sum4 = Arr.reduce(values, 0, (a, b) => a + b)
// fix: pipe(values, Num.sumAll)
export const sum5 = pipe(values, Arr.reduce(0, Num.sum))
// fix: pipeableValues.pipe(Num.sumAll)
export const sum6 = pipeableValues.pipe(Arr.reduce(0, Num.sum))

// MUST TRIGGER (increment / decrement): step callbacks on number parameters
// fix: Ref.update(counter, Num.increment)
export const step1 = Ref.update(counter, (n: number) => n + 1)
// fix: Arr.map(values, Num.decrement)
export const step2 = Arr.map(values, (n: number) => n - 1)
// fix: Arr.map(values, Num.increment)
export const step3 = Arr.map(values, (n) => ++n)
// fix: Ref.update(counter, Num.decrement)
export const step4 = Ref.update(counter, (n) => (n -= 1))
// fix: values.map(Num.decrement)
export const step5 = values.map((n) => --n)
// data-last callback inside pipe
// fix: pipe(values, Arr.map(Num.increment))
export const step6 = pipe(values, Arr.map((n: number) => n + 1))

// MUST TRIGGER (clamp) inside Effect.gen
// fix: Num.clamp(n, { minimum: 0, maximum: 10 })
export const inGen = Effect.gen(function*() {
  const n = yield* Ref.get(counter)
  return Math.min(10, Math.max(0, n))
})

// MUST TRIGGER (order): numeric comparators
// (Effect's Arr.sort comparator shapes are in preferEffectNumber_effectSort.ts:
// `(a, b) => a - b` does not type-check as an Order there.)
// fix: values.toSorted(Num.Order)
export const order1 = values.toSorted((a, b) => a - b)
// fix: values.toSorted(Order.reverse(Num.Order))
export const order2 = values.toSorted((left, right) => right - left)

// MUST TRIGGER (between): range checks with &&
// Fix only when the minimum bound is a numeric literal (it cannot be NaN):
// Num.between treats a NaN minimum as satisfied, while `x >= NaN` is false.
// A non-literal maximum alone does not prevent the fix.
// literal minimum -> fix: Num.between(score, { minimum: 0, maximum: 100 })
export const between1 = score >= 0 && score <= 100
// literal minimum -> fix: Num.between(value, { minimum: 0, maximum: upper })
export const between2 = upper >= value && 0 <= value
// literal minimum, non-literal maximum -> fix: Num.between(value, { minimum: 0, maximum: upper })
export const between3 = value >= 0 && value <= upper

// MUST TRIGGER (divide): zero-check ternary around a division
// fix: Opt.getOrElse(Num.divide(total, count), () => 0)
export const divide1 = count === 0 ? 0 : total / count
// fix: Opt.getOrElse(Num.divide(total, count), () => fallback)
export const divide2 = 0 !== count ? total / count : fallback
// fix: Opt.getOrElse(Num.divide(total, count), () => ({ empty: true }))
export const divide3 = count === 0 ? { empty: true } : total / count

// ============================================================================
// MUST TRIGGER, suggestion only (no fix): the rewrite would evaluate two
// effectful operands in another order, or change a product of 0 and NaN, or
// relies on an untyped parameter.
// ============================================================================

// MUST TRIGGER (clamp), suggestion: Num.clamp(value, { minimum: 0, maximum: limit() })
export const suggestClamp = Math.min(limit(), Math.max(0, value))
// MUST TRIGGER (multiplyAll), suggestion: Num.multiplyAll(values)
export const suggestMultiply1 = values.reduce((a, b) => a * b, 1)
// MUST TRIGGER (multiplyAll), suggestion: Num.multiplyAll(values)
export const suggestMultiply2 = Arr.reduce(values, 1, Num.multiply)
// MUST TRIGGER (increment), suggestion: names.map(Num.increment)
export const suggestIncrement = names.map((name) => name + 1)
// MUST TRIGGER (between), suggestion only: for a NaN subject `!Num.between(...)` is true
// while the native `||` check is false.
// suggestion: !Num.between(value, { minimum: 0, maximum: 100 })
export const suggestBetween1 = value < 0 || 100 < value
// MUST TRIGGER (between), suggestion only: the minimum bound is not a numeric literal and
// may be NaN: Num.between treats a NaN minimum as satisfied, while `x >= NaN` is false.
// suggestion: Num.between(value, { minimum: lower, maximum: 100 })
export const suggestBetween2 = value >= lower && value <= 100
// MUST TRIGGER (between), suggestion only: the minimum bound is not a numeric literal and
// may be NaN (same reason as suggestBetween2).
// suggestion: Num.between(value, { minimum: lowerBound, maximum: upperBound })
export const suggestBetween3 = value >= lowerBound && value <= upperBound
// MUST TRIGGER (clamp), suggestion only: an `any` operand may be a numeric string,
// which Math.min/Math.max coerce to a number while Num.clamp returns it unchanged.
// suggestion: Num.clamp(x, { minimum: 0, maximum: 10 })
export const suggestClampAny = (x: any) => Math.min(10, Math.max(0, x))
// MUST TRIGGER (clamp), suggestion only (`any` operand)
// suggestion: Num.clamp(anyValue, { minimum: 0, maximum: 10 })
export const suggestNumClampAny = Num.min(10, Num.max(0, anyValue))
// MUST TRIGGER (round), suggestion only (`any` operand)
// suggestion: Num.round(anyValue, 2)
export const suggestRoundAny = Math.round(anyValue * 100) / 100

// ============================================================================
// MUST TRIGGER, report only (no fix, no suggestion): an effectful precision or
// operand would run once instead of twice, the subject cannot be told apart
// from the bound, or a comment would be lost.
// ============================================================================

// MUST TRIGGER (round), report only
export const reportRound1 = Math.round(value * 10 ** next()) / 10 ** next()
// MUST TRIGGER (round), report only
export const reportRound2 = Math.round(10 ** digits * next()) / 10 ** digits
// MUST TRIGGER (clamp), report only: neither `value` nor `other` is a bound (no
// literal, no bound word), so the subject is ambiguous (see the clamp criterion).
export const reportClamp1 = Math.max(0, Math.min(value, other))
// MUST TRIGGER (between), report only
export const reportBetween = next() >= 0 && next() <= 10
// MUST TRIGGER (divide), report only
export const reportDivide1 = count === 0 ? 0 : next() / count
// MUST TRIGGER (divide), report only
export async function reportDivide2() {
  return count === 0 ? await fallbackAsync() : total / count
}
// MUST TRIGGER (unchangedStep), report only: n++ returns n unchanged
export const reportUnchangedStep = Arr.map(values, (n) => n++)
// MUST TRIGGER (extreme), report only
export const reportExtreme = Math.max(...values)
// MUST TRIGGER (parse), report only
export const reportParse1 = Number.isNaN(Number(input))
// MUST TRIGGER (parse), report only
const port = parseFloat(input)
if (isNaN(port)) {}
// MUST TRIGGER (clamp), report only: the fix would lose the comment
export const reportClamp2 = Math.min(10, /* upper */ Math.max(0, value))

// ============================================================================
// MUST NOT TRIGGER
// ============================================================================

// one bound only
export const smaller = Math.min(value, 10)
// three arguments
export const three = Math.min(10, Math.max(0, value), 20)
// min inside min
export const twice = Math.min(10, Math.min(0, value))
// empty range (lower bound above the upper bound)
export const empty = Math.max(10, Math.min(0, value))
// shadowed Math
export function shadowed(Math: { min: typeof globalThis.Math.min; max: typeof globalThis.Math.max }) {
  return Math.min(10, Math.max(0, value))
}
// scale and divisor differ
export const otherScale = Math.round(value * 100) / 10
// not a power of ten
export const thirds = Math.round(value * 3) / 3
// floor, not round
export const floored = Math.floor(value * 100) / 100
// start is not the identity
export const wrongStart = values.reduce((a, b) => a + b, 1)
// -0 start changes the result for an empty array
export const negativeZero = values.reduce((a, b) => a + b, -0)
// no start
export const noStart = values.reduce((a, b) => a + b)
// subtraction
export const difference = values.reduce((a, b) => a - b, 0)
// does not use the element
export const doubled = values.reduce((a, b) => a + a, 0)
// optional call
export const optional = values?.reduce((a, b) => a + b, 0)
// uses the index parameter
export const withIndex = values.reduce((a, b, index) => a + b, 0)
// already Effect
export const clamped = Num.clamp(value, { minimum: 0, maximum: 10 })
// shadowed Arr
export function local(
  Arr: { reduce: (xs: Array<number>, start: number, f: (a: number, b: number) => number) => string }
) {
  return Arr.reduce(values, 0, (a, b) => a + b)
}
// shadowed Num
export function localNum(Num: { sum: (a: number, b: number) => number }) {
  return values.reduce(Num.sum, 0)
}
// shadowed Num (clamp)
export function localMin(Num: { min: (a: number, b: number) => number; max: (a: number, b: number) => number }) {
  return Num.min(10, Num.max(0, value))
}
// data-last call
export const dataLast = Num.min(10)
// two-parameter subtraction that is not passed as a comparator
export const subtract = (a: number, b: number) => a - b
// not passed as a callback argument (same as `subtract`)
export const addOne = (n: number) => n + 1
// step of 2, extra index parameter, literal on the left
export const steps = [values.map((n) => n + 2), values.map((n, index) => n + 1), values.map((n) => 1 + n)]
// string parameter: concatenation, not increment
export const suffix = names.map((name: string) => name + 1)
export const wordSuffix = words.map((word) => word + 1)
// bigint parameter: Num.decrement does not accept bigints
export const bigDecrement = bigs.map((n) => --n)
// comparator over a property, not the elements
export const sortedBy = words.sort((a, b) => a.length - b.length)
// strict comparisons
export const strict = value > 0 && value < 10
// strings
export const letters = char >= "a" && char <= "z"
// dates
export const dates = day.date >= from && day.date <= to
// both checks on the same side
export const sameSide = value >= 0 && value >= 10
// not an equality check against zero
export const positive = count > 0 ? total / count : 0
// checks another divisor
export const otherDivisor = count === 0 ? 0 : total / other
// spread with an extra argument
export const withDefault = Math.max(...values, 0)
// conversion without a NaN check
export const converted = Number(input)
// NaN check of a value that was not parsed
export const checked = Number.isNaN(value)
// the parsed binding is reassigned before the check
let reassigned = Number(input)
reassigned = Math.sqrt(value)
export const reassignedCheck = Number.isNaN(reassigned)
