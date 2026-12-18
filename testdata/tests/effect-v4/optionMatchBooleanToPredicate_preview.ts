// @effect-diagnostics *:off
// @effect-diagnostics optionMatchBooleanToPredicate:suggestion
import { Option } from "effect"

declare const findNickname: (id: string) => Option.Option<string>

export const hasNickname = (id: string) =>
  Option.match(findNickname(id), {
    onNone: () => false,
    onSome: () => true
  })
