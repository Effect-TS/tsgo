// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import { Ref } from "effect"
import * as Arr from "effect/Array"
import * as Num from "effect/Number"

declare const values: Array<number>
declare const counter: Ref.Ref<number>

// A fix that would lose a comment is report only (no fix, no suggestion).
// The callback fixes rewrite the whole call, so comments next to the callback,
// or on another argument of the same call, would be lost.

// MUST TRIGGER (increment), report only: the leading comment would be lost
export const leading = values.map(
  // bump each element
  (n) => n + 1
)
// MUST TRIGGER (increment), report only: the trailing comment would be lost
export const trailing = Arr.map(values, (n: number) => n + 1 /* bump */)
// MUST TRIGGER (increment), report only: the comment on the other argument would be lost
export const otherArgument = Ref.update(/* the counter */ counter, (n: number) => n + 1)
