// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Option } from "effect"

declare const opt: Option.Option<number>

// MUST NOT TRIGGER: the declared tuple type contextually types `[]` and `[x]`, so the
// match is `[] | [number]`. Option.toArray(opt) is `number[]`, so the fix fails with
// TS2322.
export const tupleContext: [] | [number] = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x]
})
