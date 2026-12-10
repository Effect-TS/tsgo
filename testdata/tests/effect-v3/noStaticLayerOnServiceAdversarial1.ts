// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics noStaticLayerOnService:warning
import { Context, Layer } from "effect"

// Context.Reference class: a context tag with a default value (ContextTag on the class type)
export class SpecialNumber extends Context.Reference<SpecialNumber>()("SpecialNumber", {
  defaultValue: () => 2048
}) {
  // MUST TRIGGER: static Layer on a Context.Reference service class
  static Test = Layer.succeed(this, 42)
}
