"use client"
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import { Effect } from "effect"

declare const value: number

// The file starts with a directive prologue ("use client"). A directive only
// counts while it is the first statement, so the namespace import the fix adds
// must go after it, never above it.
// MUST TRIGGER (clamp), fix adds `import * as Num from "effect/Number"` after the directive:
// Num.clamp(value, { minimum: 0, maximum: 10 })
export const clamped = Math.min(10, Math.max(0, value))
export const program = Effect.succeed(clamped)
