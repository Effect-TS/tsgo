// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer } from "effect"

// The Context.Service base is built first and stored in a module-level constant;
// the class type is still a Context.Service (ServiceType on the class type)
const UserRepoBase = Context.Service<UserRepo, {
  readonly findById: (id: string) => Effect.Effect<string>
}>()("UserRepo")

export class UserRepo extends UserRepoBase {
  // MUST TRIGGER: static Layer on a service class whose Context.Service base is held in a constant
  static Test = Layer.succeed(this, { findById: (id: string) => Effect.succeed(id) })
}
