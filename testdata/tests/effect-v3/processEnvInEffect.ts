// @effect-v3
// @effect-diagnostics processEnvInEffect:warning
/// <reference types="node" />
import { Effect } from "effect"

// Should trigger - process.env directly inside Effect.gen
export const envInGen = Effect.gen(function*() {
  return process.env.SECRET
})

// Should trigger - bracket access inside Effect.fn
export const envInFn = Effect.fn("envInFn")(function*() {
  return process.env["API_KEY"]
})

// Should NOT trigger - process.env at module level
export const moduleEnv = process.env.PORT

// Should NOT trigger - process.env in regular function
export const regularEnv = () => process.env["HOST"]

// Should NOT trigger - process.env inside nested arrow in generator
export const nestedArrowInGen = Effect.gen(function*() {
  const fn = () => process.env.NODE_ENV
  return fn
})

// Should NOT trigger - writes and deletes inside Effect.gen
export const writeInGen = Effect.gen(function*() {
  process.env.LOG_LEVEL ??= "info"
  delete process.env.TEMP_TOKEN
})
