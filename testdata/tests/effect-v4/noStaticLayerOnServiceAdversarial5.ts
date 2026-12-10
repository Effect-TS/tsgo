// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer } from "effect"

declare const makeTestLayer: (tag: unknown) => unknown
declare const layersByName: Map<string, Layer.Layer<UserRepo>>

export class UserRepo extends Context.Service<UserRepo, {
  readonly findById: (id: string) => Effect.Effect<string>
}>()("UserRepo") {
  // MUST TRIGGER: static property whose type is a Layer through an `as` type assertion
  static Test = makeTestLayer(this) as Layer.Layer<UserRepo>
  // MUST TRIGGER: static property whose type is a Layer through a non-null assertion
  static Live = layersByName.get("UserRepo")!
}
