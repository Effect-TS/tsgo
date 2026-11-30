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

// @filename: missedPipeableOpportunity_comments.ts
// @effect-diagnostics missedPipeableOpportunity:warning
import { Effect, identity, Option } from "effect"

const source = Option.some(1)
const double = (e: Effect.Effect<number>) => Effect.map(e, (n) => n * 2)
const multiplyBy = (n: number) => (e: Effect.Effect<number>) => Effect.map(e, (m) => m * n)

// A line comment before an inner call stays with that call's step
export const leadingLine = identity(
  // Keep this reason with the inner call.
  identity(source)
)

// A comment after an inner call leads the next step
export const trailingLine = identity(
  identity(source) // trailing reason
)

// Block comments before each call and before the subject
export const blocks = /* outer */ identity(/* inner */ identity(/* subject */ source))

// Comments inside arguments and callback bodies stay where they are
export const inArguments = double(
  multiplyBy(/* factor */ 3)(
    Effect.map((n: number) => {
      // keep inside the callback
      return n + 1
    })(Effect.succeed(1))
  )
)

// Comments before closing parentheses lead the next step
export const beforeParen = double(double(Effect.succeed(1) /* after subject */) /* after inner */)
