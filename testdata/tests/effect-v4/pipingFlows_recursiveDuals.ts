// The pipeable overloads of this package return types that never stop growing
// once they are instantiated. Comparing them with the data-first overloads must
// not report an infinite instantiation on calls that have no error.
// @filename: /node_modules/recursive-duals/package.json
{ "name": "recursive-duals", "version": "1.0.0", "types": "index.d.ts" }

// @filename: /node_modules/recursive-duals/index.d.ts
export interface Box<A> { readonly value: A }
type Tail<T> = T extends Box<infer A> ? Tail<Box<Box<A>>> : never
type Nested<T> = T extends Box<infer A> ? [Nested<Box<Box<A>>>] : never
type NonDistributive<T> = [T] extends [Box<any>] ? NonDistributive<Box<T>> : never
type Keyed<T> = { [K in keyof T]: Keyed<Box<T>> }

export declare function tail<S extends Box<any>>(n: number): (self: S) => Tail<S>
export declare function tail<A>(self: Box<A>, n: number): Box<A>
export declare function nested<S extends Box<any>>(n: number): (self: S) => Nested<S>
export declare function nested<A>(self: Box<A>, n: number): Box<A>
export declare function nonDistributive<S extends Box<any>>(n: number): (self: S) => NonDistributive<S>
export declare function nonDistributive<A>(self: Box<A>, n: number): Box<A>
export declare function keyed<S extends Box<any>>(n: number): (self: S) => Keyed<S>
export declare function keyed<A>(self: Box<A>, n: number): Box<A>

// @filename: /test.ts
import { type Box, keyed, nested, nonDistributive, tail } from "recursive-duals"

declare const box: Box<number>
export const tailResult = tail(box, 1)
export const nestedResult = nested(box, 1)
export const nonDistributiveResult = nonDistributive(box, 1)
export const keyedResult = keyed(box, 1)
