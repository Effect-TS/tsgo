// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Option } from "effect"

declare const opt: Option.Option<number>
declare const optTuple: Option.Option<[number]>

// MUST NOT TRIGGER: the declared tuple type contextually types `[]` and `[x]`, so the
// match is `[] | [number]`. Option.toArray(opt) is `number[]`, so the fix fails with
// TS2322 (number[] is not assignable to [] | [number]).
export const tupleContext: [] | [number] = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x]
})

// MUST NOT TRIGGER: same as above, with a readonly tuple return type as the context.
export function tupleReturn(): readonly [] | readonly [number] {
  return Option.match(opt, {
    onNone: () => [],
    onSome: (x) => [x]
  })
}

// MUST NOT TRIGGER: same as above, in a pipeable step. opt.pipe(Option.toArray) is
// `number[]`.
export const tuplePipe: [] | [number] = opt.pipe(Option.match({
  onNone: () => [],
  onSome: (x) => [x]
}))

// MUST NOT TRIGGER: the match compiles as `[] | [number]`. The data-first
// Option.getOrElse(optTuple, () => []) does not: TS2322, `never[] | [number]` is
// not assignable to `[] | [number]`.
export const tupleElse: [] | [number] = Option.match(optTuple, {
  onNone: () => [],
  onSome: (x) => x
})
