// @effect-v4
import { Array, Effect, Record, pipe } from "effect"

declare const values: ReadonlyArray<number>
declare const effectful: (value: number, index: number) => Effect.Effect<string>

// Should trigger without options.
export const direct = Effect.all(values.map(effectful))

// Should trigger with a fallback fix when Effect.all is hidden behind a const alias.
const allAlias = Effect.all
export const aliasedAll = allAlias(values.map(effectful))

// Should trigger and carry compatible options through to Effect.forEach.
export const withOptions = Effect.all(
  values.map((value, index) => Effect.succeed(`${index}:${value}`)),
  { concurrency: 2, discard: true }
)

// The suggested replacements must type-check with the same receiver, callback,
// index parameter, and options.
export const expectedDirect = Effect.forEach(values, effectful)
export const expectedWithOptions = Effect.forEach(
  values,
  (value, index) => Effect.succeed(`${index}:${value}`),
  { concurrency: 2, discard: true }
)

// Should trigger, but should not offer an unsafe fix that drops the map generic.
export const explicitMapGeneric = Effect.all(
  values.map<Effect.Effect<string>>((value) => Effect.succeed(String(value)))
)

// Should not trigger when Effect.all mode changes the result semantics.
export const resultMode = Effect.all(values.map(effectful), { mode: "result" })
const resultOptions = { mode: "result" as const, concurrency: 2 }
export const resultModeFromOptions = Effect.all(values.map(effectful), resultOptions)

// Should not trigger for a non-array receiver with a map method.
declare const recordMapper: {
  readonly [index: number]: number
  map<B>(f: (value: number) => B): ReadonlyArray<B>
}
export const record = Effect.all(recordMapper.map((value) => Effect.succeed(value)))

// Should not trigger when the callback does not return an Effect.
// @ts-expect-error Effect.all requires Effect values
export const plainValues = Effect.all(values.map((value) => value + 1))

// Should trigger for data-last Effect.all references in piping flows, but the
// diagnostic alone cannot offer the data-first quick fix.
export const pipeDataLast = pipe(values.map(effectful), Effect.all)
export const pipeDataLastAsVoid = pipe(values.map(effectful), Effect.all, Effect.asVoid)

// Should not trigger for legitimate Effect.all inputs.
export const tuple = Effect.all([Effect.succeed(1), Effect.succeed("two")] as const)

// Should not trigger (nor crash) when the step before a data-last Effect.all
// is a bare function reference, which has no call expression of its own.
const names: ReadonlyArray<string> = ["a", "b"]
export const bareStepBeforeAll = pipe(
  names,
  Array.map((name) => [name, Effect.succeed(name.length)] as const),
  Record.fromEntries,
  Effect.all
)
declare const toEffects: (values: ReadonlyArray<number>) => ReadonlyArray<Effect.Effect<string>>
export const bareUserStepBeforeAll = pipe(values, toEffects, Effect.all)
export const bareUserStepBeforeAllAsVoid = pipe(values, toEffects, Effect.all, Effect.asVoid)
