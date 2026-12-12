// @effect-diagnostics *:off
// @effect-diagnostics emptySchemaStructInTool:warning
import { pipe, Schema } from "effect"
import { Tool } from "effect/ai"

// Reported: an empty struct as Tool.make parameters
export const GetTime = Tool.make("GetTime", {
  description: "Returns the current time",
  parameters: Schema.Struct({}),
  success: Schema.String
})

// Reported: an empty struct as Tool.dynamic parameters
export const Ping = Tool.dynamic("Ping", {
  parameters: Schema.Struct({}),
  success: Schema.String
})

// Reported: the pipe spelling of the same empty struct
export const Piped = Tool.make("Piped", {
  parameters: pipe({}, Schema.Struct)
})

// Not reported: a struct with fields
export const Search = Tool.make("Search", {
  parameters: Schema.Struct({ query: Schema.String }),
  success: Schema.String
})

// Not reported: the fields come from an identifier
const fields = {}
export const FromFields = Tool.make("FromFields", {
  parameters: Schema.Struct(fields)
})

// Not reported: the fields come from a spread
export const FromSpread = Tool.make("FromSpread", {
  parameters: Schema.Struct({ ...fields })
})

// Not reported: Tool.EmptyParams is the intended schema
export const WithEmptyParams = Tool.make("WithEmptyParams", {
  parameters: Tool.EmptyParams
})

// Not reported: an empty struct outside the parameters position
export const Empty = Schema.Struct({})
export const EmptySuccess = Tool.make("EmptySuccess", {
  success: Schema.Struct({}),
  failure: Schema.Struct({})
})

// Not reported: a parameters option of a function that is not Effect's Tool module
const makeTool = (_name: string, options: { readonly parameters: unknown }) => options
export const NotATool = makeTool("NotATool", { parameters: Schema.Struct({}) })
const OtherTool = { make: makeTool }
export const NotEffectTool = OtherTool.make("NotEffectTool", { parameters: Schema.Struct({}) })
