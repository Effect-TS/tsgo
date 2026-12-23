// @effect-v3
// Duals whose pipeable overload is generic over the container, as in
// `<S extends Iterable<any>>(n: number): (self: S) => With<S, Infer<S>>`, while
// the data-first overload is generic over its elements. They pair only when the
// pipeable overload, instantiated with the data-first parameter types, becomes
// the data-first overload.
import * as Arr from "effect/Array"
import * as Chunk from "effect/Chunk"

declare const chunk: Chunk.Chunk<number>
declare const nonEmpty: Arr.NonEmptyReadonlyArray<number>
declare const xs: Array<number>

// Effect's own duals.
export const flatMap = Arr.flatMap(xs, (n) => [n, n])
export const flatMapNonEmpty = Arr.flatMap(nonEmpty, (n): Arr.NonEmptyArray<number> => [n])
export const map = Arr.map(xs, String)
export const appendAll = Arr.appendAll(xs, xs)
export const chunkMap = Chunk.map(chunk, String)
export const chunkFlatMap = Chunk.flatMap(chunk, (n) => Chunk.of(n))
export const curried = Arr.flatMap((n: number) => [n, n])(xs)
