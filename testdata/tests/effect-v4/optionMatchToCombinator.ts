// @effect-diagnostics *:off
// @effect-diagnostics optionMatchToCombinator:suggestion
import { Array as Arr, Effect, Function, Option, Option as O, pipe } from "effect"
import { constNull, constUndefined, constVoid, identity } from "effect/Function"
import * as OptionModule from "effect/Option"

declare const opt: Option.Option<number>
declare const maybeUndefined: Option.Option<number | undefined>
declare const fallback: () => string
declare const sideEffect: () => void
declare const parse: (input: string) => Option.Option<number>

// ---------------------------------------------------------------------------
// Option.getOrNull
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.getOrNull): data-first, `() => null` and `(x) => x`.
// Fix: Option.getOrNull(opt)
export const nullDataFirst = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrNull): handler order does not matter; Function helpers
// through the Function namespace.
// Fix: Option.getOrNull(opt)
export const nullFunctionHelpers = Option.match(opt, {
  onSome: Function.identity,
  onNone: Function.constNull
})

// MUST TRIGGER (Option.getOrNull): pipeable step; the fix writes the bare operator.
// Fix: opt.pipe(Option.getOrNull)
export const nullPipeable = opt.pipe(
  Option.match({
    onNone: constNull,
    onSome: identity
  })
)

// MUST TRIGGER (Option.getOrNull): function pipe step.
// Fix: pipe(opt, Option.getOrNull)
export const nullFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => null,
    onSome: (x) => x
  })
)

// MUST TRIGGER (Option.getOrNull): curried application with Function.identity keeps
// the inferred `number | null` result.
// Fix: Option.getOrNull(opt)
export const nullCurried = Option.match({
  onNone: Function.constNull,
  onSome: Function.identity
})(opt)

// MUST TRIGGER (Option.getOrNull): parenthesized bodies and a single-return block
// identity are still plain unwraps.
// Fix: Option.getOrNull(opt)
export const nullParenthesized = Option.match(opt, {
  onNone: () => (null),
  onSome: (x) => {
    return x
  }
})

// MUST TRIGGER (Option.getOrNull): a function expression identity is dropped by the fix.
// Fix: Option.getOrNull(opt)
export const nullFunctionExpressionIdentity = Option.match(opt, {
  onNone: () => null,
  onSome: function(x) {
    return x
  }
})

// MUST TRIGGER (Option.getOrNull): the Option.match step is not the first step of the
// flow; only that step is replaced.
// Fix: parse("1").pipe(Option.map((n) => n * 2), Option.getOrNull)
export const nullLaterStep = parse("1").pipe(
  Option.map((n) => n * 2),
  Option.match({
    onNone: () => null,
    onSome: (x) => x
  })
)

// MUST TRIGGER (Option.getOrNull): aliased Option namespace; the fix keeps the alias.
// Fix: O.getOrNull(opt)
export const nullAliasedNamespace = O.match(opt, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrNull): namespace import of effect/Option.
// Fix: OptionModule.getOrNull(opt)
export const nullModuleNamespace = OptionModule.match(opt, {
  onNone: () => null,
  onSome: (x) => x
})

// ---------------------------------------------------------------------------
// Option.getOrUndefined
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.getOrUndefined): `() => undefined`.
// Fix: Option.getOrUndefined(opt)
export const undefinedDataFirst = Option.match(opt, {
  onNone: () => undefined,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrUndefined): `() => void 0`.
// Fix: Option.getOrUndefined(opt)
export const undefinedVoidZero = Option.match(opt, {
  onNone: () => void 0,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrUndefined): pipeable step with Function helpers.
// Fix: opt.pipe(Option.getOrUndefined)
export const undefinedPipeable = opt.pipe(
  Option.match({
    onNone: Function.constUndefined,
    onSome: Function.identity
  })
)

// MUST TRIGGER (Option.getOrUndefined): curried application with named Function imports.
// Fix: Option.getOrUndefined(opt)
export const undefinedCurried = Option.match({
  onNone: constUndefined,
  onSome: identity
})(opt)

// MUST TRIGGER (Option.getOrUndefined): `undefined` inside Option<A | undefined> is still
// an identity unwrap (no default parameter on onSome).
// Fix: Option.getOrUndefined(maybeUndefined)
export const undefinedInnerUndefined = Option.match(maybeUndefined, {
  onNone: () => undefined,
  onSome: (x) => x
})

// ---------------------------------------------------------------------------
// Option.toArray
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.toArray): `() => []` and `(x) => [x]`.
// Fix: Option.toArray(opt)
export const arrayDataFirst = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x]
})

// MUST TRIGGER (Option.toArray): pipeable step.
// Fix: opt.pipe(Option.toArray)
export const arrayPipeable = opt.pipe(
  Option.match({
    onSome: (x) => [x],
    onNone: () => []
  })
)

// MUST TRIGGER (Option.toArray): function pipe step.
// Fix: pipe(opt, Option.toArray)
export const arrayFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => [],
    onSome: (x) => [x]
  })
)

// ---------------------------------------------------------------------------
// Option.getOrElse
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.getOrElse): any other expression-bodied thunk; the thunk is kept.
// Fix: Option.getOrElse(opt, () => fallback())
export const elseDataFirst = Option.match(opt, {
  onNone: () => fallback(),
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse): a thunk reference is kept as is.
// Fix: opt.pipe(Option.getOrElse(fallback))
export const elsePipeable = opt.pipe(
  Option.match({
    onNone: fallback,
    onSome: Function.identity
  })
)

// MUST TRIGGER (Option.getOrElse): function pipe step with a literal default.
// Fix: pipe(opt, Option.getOrElse(() => 0))
export const elseFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => 0,
    onSome: (x) => x
  })
)

// MUST TRIGGER (Option.getOrElse): curried application with Function.identity.
// Fix: the curried Option.match becomes Option.getOrElse with the same thunk,
// applied to opt in the curried shape.
export const elseCurried = Option.match({
  onNone: fallback,
  onSome: Function.identity
})(opt)

// MUST TRIGGER (Option.getOrElse): a thunk built by Function.constant is a LazyArg.
// Fix: Option.getOrElse(opt, Function.constant(0))
export const elseConstant = Option.match(opt, {
  onNone: Function.constant(0),
  onSome: Function.identity
})

// MUST TRIGGER (Option.getOrElse): a block-bodied thunk is moved verbatim.
// Fix: Option.getOrElse(opt, () => { const value = fallback(); return value.length })
export const elseBlockThunk = Option.match(opt, {
  onNone: () => {
    const value = fallback()
    return value.length
  },
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse): a function expression thunk is moved verbatim, so its
// own this/arguments binding is unchanged.
// Fix: Option.getOrElse(opt, function() { return arguments.length })
export const elseFunctionExpressionThunk = Option.match(opt, {
  onNone: function() {
    return arguments.length
  },
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrNull): a widened onNone return
// annotation must be preserved, so the thunk is kept.
// Fix: Option.getOrElse(opt, (): null | string => null)
export const elseWidenedNullAnnotation = Option.match(opt, {
  onNone: (): null | string => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrNull): a widening assertion on onNone.
// Fix: Option.getOrElse(opt, () => null as null | string)
export const elseWidenedNullAssertion = Option.match(opt, {
  onNone: () => null as null | string,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrUndefined): `void sideEffect()` runs
// code, so it is not a plain undefined.
// Fix: Option.getOrElse(opt, () => void sideEffect())
export const elseVoidSideEffect = Option.match(opt, {
  onNone: () => void sideEffect(),
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrUndefined): Function.constVoid returns
// `void`, not `undefined`; the result type is `void | number`.
// Fix: Option.getOrElse(opt, constVoid)
export const elseConstVoid = Option.match(opt, {
  onNone: constVoid,
  onSome: identity
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrNull): a local thunk typed wider than
// null is a thunk reference, not Function.constNull itself.
// Fix: Option.getOrElse(opt, nullOrString)
const nullOrString: () => null | string = Function.constNull
export const elseTypedNullAlias = Option.match(opt, {
  onNone: nullOrString,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrElse, not Option.getOrUndefined): `undefined` here is a
// parameter, not the global undefined.
// Fix: Option.getOrElse(opt, () => undefined)
export function elseShadowedUndefined(undefined: string) {
  return Option.match(opt, {
    onNone: () => undefined,
    onSome: (x) => x
  })
}

// MUST TRIGGER (Option.toArray): a non-tuple contextual type leaves `[]` and `[x]`
// typed as arrays, and Option.toArray(opt) is assignable to it.
// Fix: Option.toArray(opt)
export const arrayArrayContext: ReadonlyArray<number> = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x]
})

// MUST TRIGGER (Option.getOrNull): the element type of an Option<unknown> is unknown in
// the data-first form, so the result stays unknown.
// Fix: Option.getOrNull(optUnknown)
declare const optUnknown: Option.Option<unknown>
export const nullUnknownElement = Option.match(optUnknown, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST TRIGGER (Option.getOrNull): a contextual type does not change `null` or the
// identity, so the specific getters keep firing under one.
// Fix: Option.getOrNull(opt)
export const nullWithContext: number | null | string = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => x
})

// ---------------------------------------------------------------------------
// MUST NOT TRIGGER
// ---------------------------------------------------------------------------

// MUST NOT TRIGGER: the declared literal union keeps `"a"` literal in the match, but
// opt.pipe(Option.getOrElse(() => "a")) does not see the contextual type and widens
// it to `string`.
export const contextLiteralPipe: "a" | "b" | number = opt.pipe(
  Option.match({
    onNone: () => "a",
    onSome: (x) => x
  })
)

// MUST NOT TRIGGER: Option.getOrElse is never suggested when the result has a
// contextual type. Here the curried fix would still compile (`as const` keeps the
// literal), but the check is the same in every spelling.
export const contextLiteralCurried: "a" | "b" | number = Option.match({
  onNone: () => "a" as const,
  onSome: Function.identity
})(opt)

// MUST NOT TRIGGER: a discriminated object literal is typed by the contextual type,
// which pipe(opt, Option.getOrElse(...)) would not see.
type Shape = { readonly kind: "none" } | { readonly kind: "some"; readonly value: number }
declare const shape: Option.Option<{ readonly kind: "some"; readonly value: number }>
export const contextObjectPipe: Shape = pipe(
  shape,
  Option.match({
    onNone: () => ({ kind: "none" }),
    onSome: (x) => x
  })
)

// MUST NOT TRIGGER: an argument position is a contextual type too.
declare const takeLiteral: (value: "a" | number) => void
takeLiteral(Option.match(opt, {
  onNone: () => "a",
  onSome: (x) => x
}))

// MUST NOT TRIGGER: a step that is not the last pipe argument is typed through the
// pipe's type parameters, which later steps can infer (an annotated parameter turns
// `() => "a"` into a literal or `() => []` into a tuple), and Option.getOrElse(thunk)
// would not see that. Option.getOrElse is not suggested for such steps.
export const elseNotLastPipeStep = opt.pipe(
  Option.match({
    onNone: () => 0,
    onSome: (x) => x
  }),
  (n) => n + 1
)

// MUST NOT TRIGGER: explicit pipe type arguments type the step the same way.
export const elsePipeTypeArguments = pipe<Option.Option<number>, number>(
  opt,
  Option.match({
    onNone: () => 0,
    onSome: (x) => x
  })
)

// MUST NOT TRIGGER: curried Option.match on an Option<unknown> is indistinguishable from
// a failed element inference, so the curried guard skips it.
export const curriedUnknownElement = Option.match({
  onNone: () => null,
  onSome: (x) => x
})(optUnknown)

// MUST NOT TRIGGER: explicit type arguments widen the result to `number | string`.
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

// MUST NOT TRIGGER: onSome parameter annotation.
export const annotatedSomeParameter = Option.match(opt, {
  onNone: () => null,
  onSome: (x: number) => x
})

// MUST NOT TRIGGER: onSome type assertion.
export const assertedSome = Option.match(opt, {
  onNone: () => undefined,
  onSome: (x) => x as number | string
})

// MUST NOT TRIGGER: onSome satisfies clause.
export const satisfiesSome = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => x satisfies number
})

// MUST NOT TRIGGER: a default parameter replaces Some(undefined) and narrows to `number`.
export const defaultParameterSome = Option.match(maybeUndefined, {
  onNone: () => 0,
  onSome: (x = 1) => x
})

// MUST NOT TRIGGER: onSome has more than a single return statement.
export const multiStatementSome = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => {
    sideEffect()
    return x
  }
})

// MUST NOT TRIGGER: onSome returns something other than its parameter.
export const otherValueSome = Option.match(opt, {
  onNone: () => null,
  onSome: () => 1
})

// MUST NOT TRIGGER: a local identity typed wider than the element type changes the result.
const widenedIdentity: (x: number) => number | string = Function.identity
export const widenedIdentityAlias = Option.match(opt, {
  onNone: () => null,
  onSome: widenedIdentity
})

// MUST NOT TRIGGER: curried application with an unannotated arrow infers the onSome
// parameter as `unknown`, so the result is `unknown`; Option.getOrNull(opt) would
// change it to `number | null`.
export const curriedUnknownIdentity = Option.match({
  onNone: () => null,
  onSome: (x) => x
})(opt)

// MUST NOT TRIGGER: curried toArray with arrows infers `unknown[] | never[]`, while
// Option.toArray(opt) is `number[]`.
export const curriedUnknownArray = Option.match({
  onNone: () => [],
  onSome: (x) => [x]
})(opt)

// MUST NOT TRIGGER: `as const` array literals infer `readonly [] | readonly [number]`.
export const readonlyTuple = Option.match(opt, {
  onNone: () => [] as const,
  onSome: (x) => [x] as const
})

// MUST NOT TRIGGER: an asserted singleton changes the array type.
export const assertedSingleton = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x] as [number]
})

// MUST NOT TRIGGER: an asserted empty array changes mutability.
export const assertedEmpty = Option.match(opt, {
  onNone: () => [] as ReadonlyArray<number>,
  onSome: (x) => [x]
})

// MUST NOT TRIGGER: a satisfies clause on the empty array.
export const satisfiesEmpty = Option.match(opt, {
  onNone: () => [] satisfies Array<number>,
  onSome: (x) => [x]
})

// MUST NOT TRIGGER: a return-annotated singleton handler.
export const annotatedSingleton = Option.match(opt, {
  onNone: () => [],
  onSome: (x): Array<number> => [x]
})

// MUST NOT TRIGGER: the singleton holds more than the value.
export const pairSome = Option.match(opt, {
  onNone: () => [],
  onSome: (x) => [x, x]
})

// MUST NOT TRIGGER: the None array is not empty, and onSome is not an identity.
export const nonEmptyNone = Option.match(opt, {
  onNone: () => [0],
  onSome: (x) => [x]
})

// MUST NOT TRIGGER: Array.empty / Array.of infer `never[] | [number, ...number[]]`.
export const arrayModuleHelpers = Option.match(opt, {
  onNone: Arr.empty,
  onSome: Arr.of
})

// MUST NOT TRIGGER: null default with a singleton onSome is neither combinator.
export const mixedNullSingleton = Option.match(opt, {
  onNone: () => null,
  onSome: (x) => [x]
})

// MUST NOT TRIGGER: lifting into Effect is optionMatchToFromOption's domain.
export const liftsToEffect = Option.match(opt, {
  onNone: () => Effect.fail("missing"),
  onSome: Effect.succeed
})

// MUST NOT TRIGGER: the handlers are not an inline object literal.
const handlers = { onNone: () => null, onSome: (x: number) => x }
export const handlersVariable = Option.match(opt, handlers)

// MUST NOT TRIGGER: a spread in the handlers object.
export const spreadHandlers = Option.match(opt, {
  ...handlers
})

// MUST NOT TRIGGER: a spread before the handlers would be dropped by the fix.
declare const makeDefaults: () => { onNone: () => string }
export const spreadBeforeHandlers = Option.match(opt, { ...makeDefaults(), onNone: () => null, onSome: (x) => x })

// MUST NOT TRIGGER: an unrelated `match` with the same surface shape.
const local = {
  match: <A, B, C>(value: A, cases: { onNone: () => B; onSome: (value: A) => C }): B | C => cases.onSome(value)
}
export const unrelatedMatch = local.match(1, {
  onNone: () => null,
  onSome: (x) => x
})

// MUST NOT TRIGGER: already using the combinators.
export const alreadyGetOrNull = Option.getOrNull(opt)
export const alreadyGetOrUndefined = opt.pipe(Option.getOrUndefined)
export const alreadyGetOrElse = Option.getOrElse(opt, fallback)
export const alreadyToArray = pipe(opt, Option.toArray)
