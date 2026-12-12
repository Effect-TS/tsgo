// @effect-v3
// @effect-diagnostics processEnv:warning
/// <reference types="node" />
import { Effect } from "effect"

// Should trigger - process.env at module level
export const moduleEnv = process.env.PORT

// Should trigger - bracket access in regular function
export const regularEnv = () => process.env["HOST"]

// Should NOT trigger - process.env directly inside Effect.gen
export const envInGen = Effect.gen(function*() {
  return process.env.SECRET
})

// Should trigger - process.env inside nested arrow in generator
export const nestedArrowInGen = Effect.gen(function*() {
  const fn = () => process.env.API_KEY
  return fn
})

// Should NOT trigger - writes and deletes set the environment, they do not read it
process.env.NODE_ENV = "production"
process.env.LOG_LEVEL ??= "info"
process.env["DEBUG"] ||= "0"
process.env.PATH += ":/opt/bin"
delete process.env.TEMP_TOKEN

// Should trigger - only the read on the right-hand side
process.env.COPY = process.env.ORIGINAL
