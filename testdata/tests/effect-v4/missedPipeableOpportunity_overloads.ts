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

// @filename: missedPipeableOpportunity_overloads.ts
// @effect-diagnostics missedPipeableOpportunity:warning
import { Effect, Schema, identity } from "effect"

declare const schema: Schema.Schema<number>
declare function withTitle<A>(schema: Schema.Schema<A>): Schema.Schema<A>
declare function jsonOf<A>(schema: Schema.Schema<A>): Schema.Schema<A>
declare function jsonOf(options: { readonly space: number }): Schema.Schema<unknown>
declare function jsonOfLast(options: { readonly space: number }): Schema.Schema<unknown>
declare function jsonOfLast<A>(schema: Schema.Schema<A>): Schema.Schema<A>

// should not trigger: passed point-free, `jsonOf` would infer from its last overload
export const direct = jsonOf(withTitle(schema))
// should not trigger: the pipe form would widen to Schema<unknown>
export const widened = jsonOfLast(withTitle(schema))

interface Walker<A> {
  readonly next: () => A
}
// a dual shaped like `Graph.topo`, whose options are optional
declare const walk: {
  (options?: { readonly reverse: boolean }): <A>(schema: Schema.Schema<A>) => Walker<A>
  <A>(schema: Schema.Schema<A>, options?: { readonly reverse: boolean }): Walker<A>
}
// should not trigger: the pipe form would infer `Walker<unknown>`
export const walker: Walker<number> = walk(identity(schema))

// should trigger on the run before the overloaded call
export const before = jsonOf(withTitle(withTitle(schema)))

// should trigger: curried calls have arguments of their own, so the pipe takes the function they return
export const curried = Effect.as(2)(Effect.map((n: number) => n + 1)(Effect.succeed(1)))
