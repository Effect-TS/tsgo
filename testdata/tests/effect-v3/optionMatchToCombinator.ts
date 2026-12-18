// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Effect, Function, Option, Option as O, pipe } from "effect"
import { constNull, constUndefined, constVoid, identity } from "effect/Function"

declare const opt: Option.Option<number>
declare const maybeUndefined: Option.Option<number | undefined>
declare const fallback: () => string
declare const sideEffect: () => void

// MUST TRIGGER (Option.getOrNull): data-first.
// Fix: Option.getOrNull(opt)
export const nullDataFirst = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrNull): pipeable step with named Function imports.
// Fix: opt.pipe(Option.getOrNull)
export const nullPipeable = opt.pipe(
  Option.match({
    onNone: constNull,
    onSome: identity
  })
)

// MUST TRIGGER (Option.getOrNull): curried application with Function.identity.
// Fix: Option.getOrNull(opt)
export const nullCurried = Option.match({
  onNone: Function.constNull,
  onSome: Function.identity
})(opt)

// MUST TRIGGER (Option.getOrUndefined): function pipe step with `() => undefined`.
// Fix: pipe(opt, Option.getOrUndefined)
export const undefinedFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => undefined,
    onSome: (x) => x
  })
)

// MUST TRIGGER (Option.getOrUndefined): aliased namespace, Function helpers.
// Fix: O.getOrUndefined(opt)
export const undefinedAliased = O.match(opt, {
  onNone: Function.constUndefined,
  onSome: Function.identity
})

// MUST TRIGGER (Option.getOrUndefined): curried, named constUndefined and identity.
// Fix: Option.getOrUndefined(opt)
export const undefinedCurried = Option.match({
  onNone: constUndefined,
  onSome: identity
})(opt)

// MUST TRIGGER (Option.toArray): data-first.
// Fix: Option.toArray(opt)
export const arrayDataFirst = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x]
})

// MUST TRIGGER (Option.toArray): pipeable step.
// Fix: opt.pipe(Option.toArray)
export const arrayPipeable = opt.pipe(
  Option.match({
    onNone: () => [],
    onSome: (x) => [x]
  })
)

// MUST TRIGGER (Option.getOrElse): expression-bodied thunk, data-first.
// Fix: Option.getOrElse(opt, () => fallback())
export const elseDataFirst = Option.match(opt, {
  onNone: () => fallback(),
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse): thunk reference in a pipeable step.
// Fix: opt.pipe(Option.getOrElse(fallback))
export const elsePipeable = opt.pipe(
  Option.match({
    onNone: fallback,
    onSome: Function.identity
  })
)

// MUST TRIGGER (Option.getOrElse, not Option.getOrNull): widened onNone annotation.
// Fix: Option.getOrElse(opt, (): null | string => null)
export const elseWidenedNull = Option.match(opt, {
  onNone: (): null | string => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrUndefined): constVoid returns `void`.
// Fix: Option.getOrElse(opt, constVoid)
export const elseConstVoid = Option.match(opt, {
  onNone: constVoid,
  onSome: identity
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrUndefined): `void sideEffect()` runs code.
// Fix: Option.getOrElse(opt, () => void sideEffect())
export const elseVoidSideEffect = Option.match(opt, {
  onNone: () => void sideEffect(),
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrNull): data-first on an Option<unknown>; the result stays unknown.
// Fix: Option.getOrNull(optUnknown)
declare const optUnknown: Option.Option<unknown>
export const nullUnknownElement = Option.match(optUnknown, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST NOT TRIGGER: a tuple contextual type types the literals as tuples; Option.toArray
// returns an array.
export const tupleContextPipe: [] | [number] = opt.pipe(
  Option.match({
    onNone: () => [],
    onSome: (x) => [x]
  })
)

// MUST NOT TRIGGER: the declared literal union keeps `"a"` literal in the match, but
// the pipeable Option.getOrElse does not see it and widens to `string`.
export const contextLiteralPipe: "a" | "b" | number = opt.pipe(
  Option.match({
    onNone: () => "a",
    onSome: (x) => x
  })
)

// MUST NOT TRIGGER: explicit type arguments widen the result.
export const explicitTypeArguments = Option.match<number, number | string>(opt, {
  onNone: () => 0,
  onSome: (x) => x
})

// MUST NOT TRIGGER: onSome transforms the value.
export const transformedSome = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => x + 1
})

// MUST NOT TRIGGER: onSome return annotation widens the result.
export const annotatedSomeReturn = Option.match(opt, {
  onNone: () => 0,
  onSome: (x): number | string => x
})

// MUST NOT TRIGGER: a default parameter replaces Some(undefined).
export const defaultParameterSome = Option.match(maybeUndefined, {
  onNone: () => 0,
  onSome: (x = 1) => x
})

// MUST NOT TRIGGER: curried with an unannotated arrow infers `unknown`.
export const curriedUnknownIdentity = Option.match({
  onNone: () => null,
  onSome: (x) => x
})(opt)

// MUST NOT TRIGGER: `as const` array literals infer a readonly tuple union.
export const readonlyTuple = Option.match(opt, {
  onNone: () => [] as const,
  onSome: (x) => [x] as const
})

// MUST NOT TRIGGER: a spread before the handlers would be dropped by the fix.
declare const makeDefaults: () => { onNone: () => string }
export const spreadBeforeHandlers = Option.match(opt, { ...makeDefaults(), onNone: () => null, onSome: (x) => x })

// MUST NOT TRIGGER: lifting into Effect is a different rule's domain.
export const liftsToEffect = Option.match(opt, {
  onNone: () => Effect.fail("missing"),
  onSome: Effect.succeed
})

// MUST NOT TRIGGER: already using the combinators.
export const alreadyGetOrNull = Option.getOrNull(opt)
export const alreadyGetOrElse = opt.pipe(Option.getOrElse(fallback))
export const alreadyToArray = Option.toArray(opt)
