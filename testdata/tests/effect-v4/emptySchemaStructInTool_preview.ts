// @effect-diagnostics *:off
// @effect-diagnostics emptySchemaStructInTool:warning
import { Schema } from "effect"
import { Tool } from "effect/ai"

// Some providers cannot generate structured output for an empty struct
export const GetTime = Tool.make("GetTime", {
  parameters: Schema.Struct({}),
  success: Schema.String
})
