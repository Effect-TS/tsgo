// @effect-diagnostics *:off
// @effect-diagnostics emptySchemaStructInTool:warning
import { Schema } from "effect"

// Not reported: a local object named Tool with a make method, no Effect Tool import
const Tool = {
  make: (_name: string, options: { readonly parameters: unknown }) => options
}
export const LocalTool = Tool.make("LocalTool", { parameters: Schema.Struct({}) })
