// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer } from "effect"

export class Greeter extends Context.Service<Greeter, {
  readonly greet: (name: string) => Effect.Effect<string>
}>()("Greeter") {
  // A static layer ships with every import of Greeter
  static Test = Layer.succeed(this, { greet: (name: string) => Effect.succeed(`hi ${name}`) })
}

// Preferred: a module-level layer tree-shakes cleanly
export const GreeterTest = Layer.succeed(Greeter, { greet: (name: string) => Effect.succeed(`hi ${name}`) })
