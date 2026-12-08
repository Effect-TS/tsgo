// @effect-diagnostics *:off
// @effect-diagnostics missedPipeableOpportunity:warning
import * as A from "effect/Array"
import { identity } from "effect/Function"
import * as O from "effect/Option"

interface Row { id: string }
declare const lookup: O.Option<[Row, ...Row[]]>
export const ids = A.map(
  A.filter(O.match(lookup, { onNone: A.empty, onSome: identity }), row => row.id !== ""),
  row => row.id
)

// A typed empty branch preserves Row through the pipe.
export const typed = A.map(
  A.filter(O.match(lookup, { onNone: A.empty<Row>, onSome: identity }), row => row.id !== ""),
  row => row.id
)
