// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Option, pipe } from "effect"

declare const opt: Option.Option<number>

// MUST NOT TRIGGER: the step is not the last pipe argument, but the next step's
// parameter type still flows back into the match, so `() => "a"` keeps the literal.
// The fix `Option.getOrElse(() => "a")` widens to `string | A` and fails with TS2345.
export const literalNextStep = pipe(
  opt,
  Option.match({ onNone: () => "a", onSome: (x) => x }),
  (v: "a" | number) => v
)
