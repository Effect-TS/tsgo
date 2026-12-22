// The pipeable overloads of this package return types that are valid as
// declared but never stop growing once they are instantiated. Comparing them
// with the data-first overloads must not report an infinite instantiation on
// calls that have no error.
// @filename: /node_modules/recursive-duals/package.json
{ "name": "recursive-duals", "version": "1.0.0", "types": "index.d.ts" }

// @filename: /node_modules/recursive-duals/index.d.ts
export interface Box<A> { readonly value: A; readonly grow: Box<Box<A>> }
type Tail<T> = T extends Box<any> ? Tail<T["grow"]> : never
type Nested<T> = T extends Box<any> ? [Nested<T["grow"]>] : never

export declare function tail<S extends Box<any>>(n: number): (self: S) => Tail<S>
export declare function tail<A>(self: Box<A>, n: number): Box<A>
export declare function nested<S extends Box<any>>(n: number): (self: S) => Nested<S>
export declare function nested<A>(self: Box<A>, n: number): Box<A>

// @filename: /test.ts
import { type Box, nested, tail } from "recursive-duals"

declare const box: Box<number>
export const tailResult = tail(box, 1)
export const nestedResult = nested(box, 1)
