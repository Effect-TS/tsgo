// @effect-diagnostics *:off
// @effect-diagnostics emptySchemaStructInTool:warning
import * as S from "effect/Schema"
import * as AiTool from "effect/ai/Tool"
import * as Ai from "effect/ai"

// Reported: the fix keeps the AiTool namespace
export const GetTime = AiTool.make("GetTime", {
  parameters: S.Struct({})
})

// Reported: the fix keeps the Ai.Tool qualifier
export const Ping = Ai.Tool.dynamic("Ping", {
  parameters: S.Struct({})
})

// Reported without a quick fix: no Tool qualifier to reuse at the call site
import { make } from "effect/ai/Tool"
export const Bare = make("Bare", {
  parameters: S.Struct({})
})
