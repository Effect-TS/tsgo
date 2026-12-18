// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Option, pipe } from "effect"

declare const optUnknown: Option.Option<unknown>

// MUST TRIGGER (Option.getOrNull): data-first. The `unknown` element type comes from the
// subject Option, not from a curried call that could not infer it. The match is
// `unknown` and so is Option.getOrNull(optUnknown), so the fix keeps the type.
// Fix: Option.getOrNull(optUnknown)
export const unknownDataFirst = Option.match(optUnknown, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrUndefined): function pipe step on an Option<unknown>.
// Fix: pipe(optUnknown, Option.getOrUndefined)
export const unknownPipe = pipe(
  optUnknown,
  Option.match({
    onNone: () => undefined,
    onSome: (x) => x
  })
)
