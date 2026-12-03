// @effect-v3
// @filename: tsconfig.json
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "pipeableMinArgCount": 2
      }
    ]
  }
}

// @filename: missedPipeableOpportunity_dataFirst.ts
// @effect-v3
// @effect-diagnostics missedPipeableOpportunity:warning
import { Array, Effect, Layer, Option } from "effect"
import * as Context from "effect/Context"

declare const option: Option.Option<number>
declare const f: (n: number) => Option.Option<number>
declare const g: (n: number) => string

// should trigger: data-first calls are steps
export const dataFirst = Option.map(Option.flatMap(option, f), g)

// should trigger: curried and data-first calls mixed
export const mixed = Option.map(Option.flatMap(f)(option), g)

// should trigger: a unary call wrapping a data-first call
export const effect = Effect.asVoid(Effect.map(Effect.succeed(1), (n) => n + 1))

class Cache extends Context.Tag("Cache")<Cache, { readonly size: number }>() {}
declare const makeCache: Effect.Effect<{ readonly size: number }>

// should trigger: data-last calls are steps
export const dataLast = Layer.fresh(Layer.effect(Cache, makeCache))

declare function cacheTag(): typeof Cache
// should not trigger: piping would evaluate makeCache before cacheTag()
export const dataLastCall = Layer.fresh(Layer.effect(cacheTag(), makeCache))

// should not trigger: the pipe form would drop the explicit type arguments
export const typeArguments = Option.map(Option.flatMap<number, number>(option, f), g)

declare const xs: ReadonlyArray<number>
// should not trigger: a plain array has no pipe method
export const array = Array.reduce(Array.map(xs, (n) => n + 1), 0, (acc, n) => acc + n)

declare function jsonOf<A>(value: Option.Option<A>): Option.Option<A>
declare function jsonOf(options: { readonly space: number }): Option.Option<unknown>
// should trigger only on the run before the overloaded call, which is not piped point-free
export const overloaded = jsonOf(Option.map(Option.flatMap(option, f), g))
