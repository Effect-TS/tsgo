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
// @effect-diagnostics missedPipeableOpportunity:warning
import { Array, Context, Effect, Layer, Option } from "effect"
import { identity } from "effect/Function"

declare const option: Option.Option<number>
declare const f: (n: number) => Option.Option<number>
declare const g: (n: number) => string

// should trigger: data-first calls are steps
export const dataFirst = Option.map(Option.flatMap(option, f), g)

// should trigger: curried and data-first calls mixed
export const mixed = Option.map(Option.flatMap(f)(option), g)

// should trigger: a unary call wrapping a data-first call
export const effect = Effect.asVoid(Effect.map(Effect.succeed(1), (n) => n + 1))

class Cache extends Context.Service<Cache, { readonly size: number }>()("Cache") {}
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

declare function makeF(): typeof f
declare function makeG(): typeof g
declare let current: typeof g
function declared(n: number): string {
  return String(n)
}

// should not trigger: piping would call makeG() before Option.flatMap runs f
export const laterFactory = Option.map(Option.flatMap(option, f), makeG())
// should not trigger: f could reassign current before Option.map reads it
export const laterRead = Option.map(Option.flatMap(option, f), current)
// should not trigger: an object literal reading current
export const laterObjectRead = Option.match(Option.flatMap(option, f), { onNone() { return "none" }, onSome: current })
// should trigger: the first step's arguments keep their order in the pipe
export const firstFactory = Option.map(Option.flatMap(option, makeF()), g)
// should trigger: a function declaration, an import, a module member and an object of fixed values cannot change
export const laterDeclared = Option.map(Option.flatMap(option, f), declared)
export const laterImported = Option.map(Option.flatMap(option, f), identity)
export const laterModuleMember = Option.orElse(Option.flatMap(option, f), Option.none)
export const laterObject = Option.match(Option.flatMap(option, f), { onNone: () => "none", onSome: g })
// should trigger only from the step taking makeG(), which starts the pipe
export const cutAfterFactory = Option.map(Option.map(Option.flatMap(option, f), makeG()), (s) => s.length)
