// @effect-diagnostics *:off
import { Option } from "effect"

declare const findNickname: (id: string) => Option.Option<string>

export const nickname = (id: string) =>
  Option.match(findNickname(id), {
    onNone: () => null,
    onSome: (name) => name
  })
