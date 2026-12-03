// @effect-v3
// Duals shaped like Effect's Array.sort: the pipeable overload's returned
// function declares its `self` type as a binder constrained by the data-first
// `self` type (`<A extends B, S extends Iterable<A>>(self: S) => …`) and writes
// its result in terms of that binder. With `self`-named subjects the self-dual
// fallback pairs them, and the call-site witness still has to fit. Like
// Array.sort, the dual also declares a non-empty data-first overload before the
// Iterable one: when overload resolution picks it, the other data-first
// overload of the same dual is paired instead.
import * as Arr from "effect/Array"
import * as Num from "effect/Number"

interface Order<A> { (self: A, that: A): -1 | 0 | 1 }
type Infer<S extends Iterable<any>> = S extends ReadonlyArray<infer A> ? A : S extends Iterable<infer A> ? A : never
type With<S extends Iterable<any>, A> = S extends readonly [any, ...Array<any>] ? [A, ...Array<A>] : Array<A>

declare const sortBy: {
  <B>(O: Order<B>): <A extends B, S extends Iterable<A>>(self: S) => With<S, Infer<S>>
  <A extends B, B>(self: readonly [A, ...Array<A>], O: Order<B>): [A, ...Array<A>]
  <A extends B, B>(self: Iterable<A>, O: Order<B>): Array<A>
}

// Same overload pair, but the subject is not `self`-named: stays unmatched.
declare const sortByUnnamed: {
  <B>(O: Order<B>): <A extends B, S extends Iterable<A>>(input: S) => With<S, Infer<S>>
  <A extends B, B>(input: Iterable<A>, O: Order<B>): Array<A>
}

// The returned binder is constrained by something other than the data-first
// `self` type: stays unmatched.
declare const sortByOtherConstraint: {
  <B>(O: Order<B>): <A extends B, S extends ReadonlyArray<string>>(self: S) => With<S, Infer<S>>
  <A extends B, B>(self: Iterable<A>, O: Order<B>): Array<A>
}

// The returned result does not depend on the subject: stays unmatched.
declare const sortByConstantResult: {
  <B>(O: Order<B>): <A extends B, S extends Iterable<A>>(self: S) => number
  <A extends B, B>(self: Iterable<A>, O: Order<B>): Array<A>
}

declare const values: Array<number>
declare const nonEmpty: [number, ...Array<number>]
declare const byNumber: Order<number>

// Normalizes: data-first.
export const dataFirst = sortBy(values, byNumber)
// Normalizes: curried application of the pipeable overload.
export const curried = sortBy(byNumber)(values)
// Normalizes: overload resolution picks the non-empty data-first overload.
export const nonEmptySubject = sortBy(nonEmpty, byNumber)
// Normalizes: Effect's Array.sort, data-first.
export const arraySort = Arr.sort(values, Num.Order)
export const arraySortNonEmpty = Arr.sort(nonEmpty, Num.Order)

// Stays unmatched.
export const unnamed = sortByUnnamed(values, byNumber)
export const otherConstraint = sortByOtherConstraint(values, byNumber)
export const constantResult = sortByConstantResult(values, byNumber)
