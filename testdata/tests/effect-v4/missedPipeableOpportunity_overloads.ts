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
import { Effect, Graph, Schema, identity } from "effect"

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

declare const graph: Graph.Graph<string, never, "directed">
// should not trigger: `Graph.topo` is a dual, so it has two call signatures
export const walker: Graph.NodeWalker<string> = Graph.topo(identity(graph))

// should trigger on the run before the overloaded call
export const before = jsonOf(withTitle(withTitle(schema)))

// should trigger: a curried call has already chosen its overload
export const curried = Effect.as(2)(Effect.map((n: number) => n + 1)(Effect.succeed(1)))
