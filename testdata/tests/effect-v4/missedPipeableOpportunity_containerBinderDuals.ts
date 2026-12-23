// @effect-diagnostics *:off
// @effect-diagnostics missedPipeableOpportunity:warning
// The pipeable overloads of these duals are generic over the container
// (`<S extends Iterable<any>>(self: S)`), the data-first ones over its elements.
import { Array, Chunk, Option, Result } from "effect"

declare const opt: Option.Option<number>
declare const chunk: Chunk.Chunk<number>
declare const neChunk: Chunk.NonEmptyChunk<number>
declare const nonEmpty: Array.NonEmptyReadonlyArray<number>
const inc = (n: number): number => n + 1
const dup = (n: number): ReadonlyArray<number> => [n, n + 1]
const keepPositive = (n: number): Result.Result<number, void> => n > 0 ? Result.succeed(n) : Result.failVoid

// Reported.
export const arrayFlatMap = Array.flatMap(Option.toArray(opt), dup)
export const chunkMap = Chunk.map(Chunk.filterMap(chunk, keepPositive), inc)
export const chunkFlatMap = Chunk.flatMap(Chunk.filterMap(chunk, keepPositive), (n) => Chunk.of(n))
export const appendAllReference = Array.map(Array.appendAll(chunk, nonEmpty), inc)

// Not reported: in a pipe the literal is inferred as `number[]`, and the
// result is no longer a non-empty array.
export const appendAllLiteral = Array.map(Array.appendAll(chunk, [0]), inc)
export const flatMapLiteral = Array.flatMap(Chunk.toReadonlyArray(neChunk), (n) => [n])
export const flatMapLiteralBlock = Array.flatMap(Chunk.toReadonlyArray(neChunk), (n) => {
  return [n]
})
export const stillNonEmpty = [
  Array.headNonEmpty(appendAllLiteral),
  Array.headNonEmpty(flatMapLiteral),
  Array.headNonEmpty(flatMapLiteralBlock)
]
