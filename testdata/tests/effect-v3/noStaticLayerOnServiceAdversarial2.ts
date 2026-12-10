// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer } from "effect"

// The Context.Tag base is built first and stored in a module-level constant;
// the class type is still a Context.Tag (ContextTag on the class type)
const UserRepoBase = Context.Tag("UserRepo")<UserRepo, {
  readonly findById: (id: string) => Effect.Effect<string>
}>()

export class UserRepo extends UserRepoBase {
  // MUST TRIGGER: static Layer on a service class whose Context.Tag base is held in a constant
  static Test = Layer.succeed(this, { findById: (id: string) => Effect.succeed(id) })
}
