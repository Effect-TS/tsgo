// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Option, pipe } from "effect"

declare const opt: Option.Option<number>
declare const optTuple: Option.Option<[number]>

// MUST NOT TRIGGER: the step is not the last pipe argument, but the next step's
// parameter type still flows back into the match, so `() => "a"` keeps the literal and
// the match step is `(a: Option<number>) => number | "a"`. The fix
// `Option.getOrElse(() => "a")` widens to `string | A` and fails with TS2345
// (not assignable to `(a: Option<number>) => number | "a"`).
export const literalNextStep = pipe(
  opt,
  Option.match({ onNone: () => "a", onSome: (x) => x }),
  (v: "a" | number) => v
)

// MUST NOT TRIGGER: same with a tuple. The next step types `[]` as a tuple; the fix
// `Option.getOrElse(() => [])` is `A | never[]` and fails with TS2345.
export const tupleNextStep = pipe(
  optTuple,
  Option.match({ onNone: () => [], onSome: (x) => x }),
  (t: [] | [number]) => t
)

// MUST NOT TRIGGER: same in a pipeable step that is not the last argument.
export const tupleNextStepPipeable = optTuple.pipe(
  Option.match({ onNone: () => [], onSome: (x) => x }),
  (t: [] | [number]) => t
)

// MUST NOT TRIGGER: explicit pipe type arguments type the match step as
// `(a: Option<[number]>) => [] | [number]`, so `[]` is a tuple. The fix
// `Option.getOrElse(() => [])` is `A | never[]` and fails with TS2345.
export const explicitPipeTypeArgs = pipe<Option.Option<[number]>, [] | [number]>(
  optTuple,
  Option.match({ onNone: () => [], onSome: (x) => x })
)
