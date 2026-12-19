// @filename: factory.ts
// @effect-diagnostics *:off
// @effect-diagnostics missingPipeableSignature:warning
export interface Callable {
  (first: string, second: number): string
}

export type Pipeable = (second: number) => (first: string) => string

export declare const make: () => Callable

// Reported here, in the file that declares the signature.
export const implementation = (first: string, second: number): string => `${first}${second}`

// @filename: defaultArrow.ts
// @effect-diagnostics *:off
// @effect-diagnostics missingPipeableSignature:warning
import type { Callable } from "./factory.js"

// Reported: an inline default export is checked like the initializer of a variable.
export default ((first, second) => first.repeat(second)) as Callable

// @filename: defaultDual.ts
// @effect-diagnostics *:off
// @effect-diagnostics missingPipeableSignature:warning
import { dual } from "effect/Function"
import type { Callable } from "./factory.js"

export default dual<(second: string) => (first: string) => string, Callable>(
  2,
  (first, second) => first.repeat(second)
)

// @filename: defaultFactory.ts
// @effect-diagnostics *:off
// @effect-diagnostics missingPipeableSignature:warning
import { make } from "./factory.js"

// Not reported: the default export is the result of a factory.
export default make()

// @filename: missingPipeableSignature_foreignSignatures.ts
// @effect-diagnostics *:off
// @effect-diagnostics missingPipeableSignature:warning
import { dual } from "effect/Function"
import * as Schema from "effect/Schema"
import * as Html from "effect/ui/html/Html"
import type { Callable, Pipeable } from "./factory.js"
import { implementation, make } from "./factory.js"

type Mismatched = (second: string) => (first: string) => string

// Reported: this file declares the call signature.
export const fromDual = dual(2, (self: ReadonlyArray<string>, index: number): string => self[index])

export const annotated: {
  (self: ReadonlyArray<string>, index: number): string
} = (self, index) => self[index]

interface LocalResult<T> {
  (self: T, count: number): T
}
declare function build<T>(value: T): LocalResult<T>
export const localGeneric = build(1)

// Reported: another file declares the call signature, and the initializer is an arrow function, a function
// expression or a call of `dual`. The body of the `dual` call can come from another file.
export const times: Callable = (first, second) => first.repeat(second)

export const named: Callable = function repeat(first, second) {
  return first.repeat(second)
}

export const viaTypeof: typeof implementation = (first, second) => first.repeat(second)

export const mismatch = dual<Mismatched, Callable>(2, (first, second) => first.repeat(second))

export const externalBody = dual<Mismatched, Callable>(2, implementation)

// Reported: parentheses, `as`, `satisfies` and `!` around the initializer or the `dual` callee do not hide it.
export const parenthesized: Callable = ((first, second) => first.repeat(second))

export const asserted = ((first, second) => first.repeat(second)) as Callable

export const satisfied: Callable = ((first, second) => first.repeat(second)) satisfies Callable

export const nonNull: Callable = ((first, second) => first.repeat(second))!

export const parenthesizedDual = (dual<Mismatched, Callable>(2, (first, second) => first.repeat(second)))

export const assertedDual = dual<Mismatched, Callable>(2, (first, second) => first.repeat(second)) as Callable

export const parenthesizedCallee = (dual)<Mismatched, Callable>(2, (first, second) => first.repeat(second))

// Reported once, for the signature that this file declares.
export const mixed: Callable & { (first: number, second: number): number } = null as any

// Not reported: the data-first signature has a pipeable overload, and one of the two is imported.
export const paired: Callable & { (second: number): (first: string) => string } = null as any

export const pairedDual = dual<(second: number) => (first: string) => string, Callable>(
  2,
  (first, second) => first.repeat(second)
)

export const pairedLocal = dual<Pipeable, (first: string, second: number) => string>(
  2,
  (first, second) => first.repeat(second)
)

// Not reported: another file declares the call signature, and the initializer is none of the expressions above.
export const Hello = Html.component({
  name: "Hello",
  props: Schema.Struct({ name: Schema.String }),
  model: Schema.Null,
  message: Schema.Never
}).make({
  init: () => null,
  update: {},
  view: (h) => h.p.children(h.props.name)
})

export const fromFactory = make()

export const annotatedForeign: Callable = make()

export const wrappedFactory = (make() as Callable)!

export const reexported = implementation
