// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Effect, Layer } from "effect"

export class Notifier extends Context.Service<Notifier, {
  readonly notify: (msg: string) => Effect.Effect<void>
}>()("Notifier") {
  // MUST TRIGGER: static property whose value is an arrow function returning a Layer, checked with `satisfies`
  static makeLayer = ((prefix: string) =>
    Layer.succeed(Notifier, {
      notify: (msg: string) => Effect.log(prefix + msg)
    })) satisfies (prefix: string) => Layer.Layer<Notifier>
}
