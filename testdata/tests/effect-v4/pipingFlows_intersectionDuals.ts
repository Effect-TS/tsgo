// Duals typed as an intersection of two function types, as Effect v4 declares
// Ref.update: each overload is its own function type node, so the overloads do
// not share a declaration symbol. They are still one dual.
import { Ref } from "effect"

interface Box<A> { readonly value: A }

declare const modify: (<A>(f: (a: A) => A) => (self: Box<A>) => Box<A>) & (<A>(self: Box<A>, f: (a: A) => A) => Box<A>)

// Two unrelated function types joined in an intersection, with no dual shape.
declare const unrelated: ((label: string) => (self: Box<number>) => string) & ((self: Box<number>, count: number) => number)

declare const box: Box<number>
declare const counter: Ref.Ref<number>

// Normalizes: data-first step on an intersection-typed dual.
export const dataFirst = modify(box, (n) => n + 1)
// Not decomposed: the curried path still requires one declaration symbol, so
// the factory call stays the callee of a plain call step.
export const curried = modify((n: number) => n + 1)(box)
// Normalizes: Effect v4 Ref.update, data-first.
export const refUpdate = Ref.update(counter, (n) => n + 1)
// Normalizes: Effect v4 Ref.modify, data-first.
export const refModify = Ref.modify(counter, (n): [string, number] => [String(n), n + 1])

// Stays unmatched: the constituents are not a dual.
export const notADual = unrelated(box, 1)
