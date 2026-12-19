// @effect-diagnostics *:off
// @effect-diagnostics optionMatchBooleanToPredicate:suggestion
import { Array as Arr, Effect, Function, Option, Option as O, pipe, Predicate } from "effect"
import { constFalse, constTrue, identity } from "effect/Function"
import * as OptionModule from "effect/Option"
import { match as matchOption } from "effect/Option"

interface User {
  readonly active: boolean
  readonly role: "member" | "admin"
  readonly name: string
  readonly age: number
}

interface Admin extends User {
  readonly role: "admin"
}

declare const opt: Option.Option<User>
declare const adminOpt: Option.Option<Admin>
declare const maybeUser: Option.Option<User | undefined>
declare const optBool: Option.Option<boolean>
declare const optMixed: Option.Option<string | number>
declare const users: ReadonlyArray<Option.Option<User>>
declare const isAdmin: (u: User) => u is Admin
declare const isActive: Predicate.Predicate<User>
declare const fallbackUser: User
declare const sideEffect: () => void
declare const parse: (input: string) => Option.Option<User>

// ---------------------------------------------------------------------------
// Option.isSome: onNone false, onSome constant true
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.isSome): data-first, issue example.
// Fix: Option.isSome(opt)
export const hasUser = Option.match(opt, { onNone: () => false, onSome: () => true })

// MUST TRIGGER (Option.isSome): pipeable step with Function.constFalse / Function.constTrue;
// the fix writes the bare unary operator.
// Fix: opt.pipe(Option.isSome)
export const hasUserPipeable = opt.pipe(
  Option.match({
    onNone: Function.constFalse,
    onSome: Function.constTrue
  })
)

// MUST TRIGGER (Option.isSome): function pipe step with an ignored `_` parameter.
// Fix: pipe(opt, Option.isSome)
export const hasUserFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => false,
    onSome: (_) => true
  })
)

// MUST TRIGGER (Option.isSome): curried application; `() => true` needs no element type.
// Fix: Option.isSome(opt)
export const hasUserCurried = Option.match({
  onNone: () => false,
  onSome: () => true
})(opt)

// MUST TRIGGER (Option.isSome): curried application with an ignored `_` parameter. The
// curried unknown-parameter guard applies only to Option.exists predicates, never to
// constant handlers whose parameter is unused.
// Fix: Option.isSome(opt)
export const hasUserCurriedIgnoredParameter = Option.match({ onNone: () => false, onSome: (_) => true })(opt)

// MUST TRIGGER (Option.isSome): handler order does not matter; named constFalse / constTrue imports.
// Fix: Option.isSome(opt)
export const hasUserNamedHelpers = Option.match(opt, {
  onSome: constTrue,
  onNone: constFalse
})

// MUST TRIGGER (Option.isSome): a declared but unreferenced parameter is still a constant handler.
// Fix: Option.isSome(opt)
export const hasUserUnusedParameter = Option.match(opt, {
  onNone: () => false,
  onSome: (user) => true
})

// MUST TRIGGER (Option.isSome): parenthesized bodies and a single-return block body.
// Fix: Option.isSome(opt)
export const hasUserParenthesized = Option.match(opt, {
  onNone: () => (false),
  onSome: () => {
    return true
  }
})

// MUST TRIGGER (Option.isSome): quoted property names.
// Fix: opt.pipe(Option.isSome)
export const hasUserQuoted = opt.pipe(Option.match({
  "onNone": () => false,
  "onSome": () => true
}))

// MUST TRIGGER (Option.isSome): the Option.match step is not the first step; only that
// step is replaced.
// Fix: parse("1").pipe(Option.filter((u) => u.active), Option.isSome)
export const hasUserLaterStep = parse("1").pipe(
  Option.filter((u) => u.active),
  Option.match({
    onNone: () => false,
    onSome: () => true
  })
)

// MUST TRIGGER (Option.isSome): a step followed by later steps; the result stays boolean.
// Fix: opt.pipe(Option.isSome, (b) => !b)
export const hasUserNotLastStep = opt.pipe(
  Option.match({
    onNone: () => false,
    onSome: () => true
  }),
  (b) => !b
)

// MUST TRIGGER (Option.isSome): aliased Option namespace; the fix keeps the alias.
// Fix: O.isSome(opt)
export const hasUserAliased = O.match(opt, { onNone: () => false, onSome: () => true })

// MUST TRIGGER (Option.isSome): namespace import of effect/Option.
// Fix: OptionModule.isSome(opt)
export const hasUserModuleNamespace = OptionModule.match(opt, { onNone: () => false, onSome: () => true })

// MUST TRIGGER (Option.isSome): a boolean contextual type does not change anything.
// Fix: Option.isSome(opt)
export const hasUserContextual: boolean = Option.match(opt, { onNone: () => false, onSome: () => true })

// MUST TRIGGER (Option.isSome): inside a callback; the fixed callback becomes a type
// predicate, so the filtered array narrows to Array<Option.Some<User>> (documented caveat).
// Fix: Arr.filter(users, (o) => Option.isSome(o))
export const someUsers = Arr.filter(users, (o) => Option.match(o, { onNone: () => false, onSome: () => true }))

// MUST TRIGGER (Option.isSome): an exported single-expression wrapper; the fix turns the
// inferred `.d.ts` return type from `boolean` into `o is Option.Some<User>` (documented caveat).
// Fix: Option.isSome(o)
export const isPresent = (o: Option.Option<User>) => Option.match(o, { onNone: () => false, onSome: () => true })

// MUST TRIGGER (Option.isSome): inside an if condition; after the fix `o` narrows in the branches.
// Fix: Option.isSome(o)
export function describe(o: Option.Option<User>) {
  if (Option.match(o, { onNone: () => false, onSome: () => true })) {
    return "present"
  }
  return "missing"
}

// MUST TRIGGER (Option.isSome): inside Effect.gen.
// Fix: Option.isSome(opt)
export const hasUserInGen = Effect.gen(function*() {
  const found = Option.match(opt, { onNone: () => false, onSome: () => true })
  return found
})

// MUST TRIGGER (Option.isSome): named import of match from effect/Option; reported, but no
// quick fix (there is no Option namespace to qualify isSome with).
export const hasUserNamedImport = matchOption(opt, { onNone: () => false, onSome: () => true })

// ---------------------------------------------------------------------------
// Option.isNone: onNone true, onSome constant false
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.isNone): data-first, issue example.
// Fix: Option.isNone(opt)
export const missingUser = Option.match(opt, { onNone: () => true, onSome: () => false })

// MUST TRIGGER (Option.isNone): pipeable step with Function helpers.
// Fix: opt.pipe(Option.isNone)
export const missingUserPipeable = opt.pipe(
  Option.match({
    onNone: Function.constTrue,
    onSome: Function.constFalse
  })
)

// MUST TRIGGER (Option.isNone): function pipe step with an ignored `_` parameter.
// Fix: pipe(opt, Option.isNone)
export const missingUserFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => true,
    onSome: (_) => false
  })
)

// MUST TRIGGER (Option.isNone): curried application.
// Fix: Option.isNone(opt)
export const missingUserCurried = Option.match({
  onNone: constTrue,
  onSome: constFalse
})(opt)

// MUST TRIGGER (Option.isNone): Option<User | undefined>; Some(undefined) is still Some.
// Fix: Option.isNone(maybeUser)
export const missingMaybeUser = Option.match(maybeUser, { onNone: () => true, onSome: () => false })

// ---------------------------------------------------------------------------
// Option.exists: onNone false, onSome a boolean predicate or refinement
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.exists): data-first with an inline predicate, issue example.
// Fix: Option.exists(opt, (u) => u.active)
export const hasActiveUser = Option.match(opt, { onNone: () => false, onSome: (u) => u.active })

// MUST TRIGGER (Option.exists): a refinement reference, issue example; the fixed result is
// the type predicate `opt is Option.Option<Admin>` (documented caveat).
// Fix: Option.exists(opt, isAdmin)
export const hasAdmin = Option.match(opt, { onNone: () => false, onSome: isAdmin })

// MUST TRIGGER (Option.exists): pipeable step with an inline comparison.
// Fix: opt.pipe(Option.exists((u) => u.role === "admin"))
export const hasAdminPipeable = opt.pipe(
  Option.match({
    onNone: () => false,
    onSome: (u) => u.role === "admin"
  })
)

// MUST TRIGGER (Option.exists): function pipe step with a refinement reference.
// Fix: pipe(opt, Option.exists(isAdmin))
export const hasAdminFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: () => false,
    onSome: isAdmin
  })
)

// MUST TRIGGER (Option.exists): curried application with an annotated predicate. The
// curried Option.exists(pred)(opt) does not compile (NoInfer<A> in both curried overloads,
// TS2769), so the fix rewrites the step to the data-first form.
// Fix: Option.exists(opt, (u: User) => u.active)
export const hasActiveUserCurried = Option.match({
  onNone: () => false,
  onSome: (u: User) => u.active
})(opt)

// MUST TRIGGER (Option.exists): curried application with a refinement reference; data-first fix.
// Fix: Option.exists(opt, isAdmin)
export const hasAdminCurried = Option.match({
  onNone: constFalse,
  onSome: isAdmin
})(opt)

// MUST TRIGGER (Option.exists): curried application whose input is an earlier step; the
// data-first fix moves that input into the first argument.
// Fix: Option.exists(Option.filter(opt, (u) => u.active), isAdmin)
export const hasActiveAdminCurried = Option.match({
  onNone: () => false,
  onSome: isAdmin
})(Option.filter(opt, (u) => u.active))

// MUST TRIGGER (Option.exists): curried application whose onSome is a call expression;
// reported, but no quick fix. The data-first rewrite Option.exists(opt, Predicate.not(isAdmin))
// would evaluate the input before the predicate expression, reversing the original order. The
// curried data-first fix applies only when onSome is an arrow function, a function
// expression, an identifier or a property access chain.
export const hasNonAdminCurried = Option.match({ onNone: () => false, onSome: Predicate.not(isAdmin) })(opt)

// MUST TRIGGER (Option.exists): data-first counterpart with a call expression onSome; the
// data-first spelling already evaluates the input first, so the order is unchanged.
// Fix: Option.exists(opt, Predicate.not(isAdmin))
export const hasNonAdmin = Option.match(opt, { onNone: () => false, onSome: Predicate.not(isAdmin) })

// MUST TRIGGER (Option.exists): a Predicate-typed reference and Function.constFalse.
// Fix: Option.exists(opt, isActive)
export const hasActiveReference = Option.match(opt, { onNone: Function.constFalse, onSome: isActive })

// MUST TRIGGER (Option.exists): negated predicate.
// Fix: Option.exists(opt, (u) => !u.active)
export const hasInactiveUser = Option.match(opt, { onNone: () => false, onSome: (u) => !u.active })

// MUST TRIGGER (Option.exists): a multi-statement predicate is moved verbatim.
// Fix: Option.exists(opt, (u) => { const role = u.role; return role === "admin" && u.active })
export const hasActiveAdminBlock = Option.match(opt, {
  onNone: () => false,
  onSome: (u) => {
    const role = u.role
    return role === "admin" && u.active
  }
})

// MUST TRIGGER (Option.exists): a function expression predicate is moved verbatim.
// Fix: Option.exists(opt, function(u) { return u.age >= 18 })
export const hasAdultUser = Option.match(opt, {
  onNone: () => false,
  onSome: function(u) {
    return u.age >= 18
  }
})

// MUST TRIGGER (Option.exists): a parameter annotation equal to the element type.
// Fix: Option.exists(opt, (u: User) => u.active)
export const hasActiveAnnotated = Option.match(opt, { onNone: () => false, onSome: (u: User) => u.active })

// MUST TRIGGER (Option.exists): a `boolean` return annotation on the predicate.
// Fix: Option.exists(opt, (u): boolean => u.active)
export const hasActiveReturnAnnotated = Option.match(opt, {
  onNone: () => false,
  onSome: (u): boolean => u.active
})

// MUST TRIGGER (Option.exists): an explicit type-predicate annotation on the predicate.
// Fix: Option.exists(opt, (u): u is Admin => u.role === "admin")
export const hasAdminInlineRefinement = Option.match(opt, {
  onNone: () => false,
  onSome: (u): u is Admin => u.role === "admin"
})

// MUST TRIGGER (Option.exists): a TS 5.5 inferred type predicate; the fixed result becomes
// `optMixed is Option.Option<string>` (documented caveat).
// Fix: Option.exists(optMixed, (x) => typeof x === "string")
export const hasString = Option.match(optMixed, { onNone: () => false, onSome: (x) => typeof x === "string" })

// MUST TRIGGER (Option.exists): Option<boolean> with a non-identity predicate.
// Fix: Option.exists(optBool, (b) => !b)
export const hasFalse = Option.match(optBool, { onNone: () => false, onSome: (b) => !b })

// MUST TRIGGER (Option.exists): a step followed by later steps.
// Fix: opt.pipe(Option.exists((u) => u.active), (b) => !b)
export const hasActiveNotLastStep = opt.pipe(
  Option.match({
    onNone: () => false,
    onSome: (u) => u.active
  }),
  (b) => !b
)

// MUST TRIGGER (Option.exists): aliased namespace; the fix keeps the alias.
// Fix: O.exists(opt, (u) => u.active)
export const hasActiveAliased = O.match(opt, { onNone: () => false, onSome: (u) => u.active })

// MUST TRIGGER (Option.exists): inside Effect.fn.
// Fix: Option.exists(o, (u) => u.active)
export const checkActive = Effect.fn("checkActive")(function*(o: Option.Option<User>) {
  return Option.match(o, { onNone: () => false, onSome: (u) => u.active })
})

// ---------------------------------------------------------------------------
// MUST NOT TRIGGER
// ---------------------------------------------------------------------------

// MUST NOT TRIGGER: onNone true with a non-constant predicate has no single Option
// combinator without negating the predicate (issue exclusion).
export const noneOrActive = Option.match(opt, { onNone: () => true, onSome: (u) => u.active })

// MUST NOT TRIGGER: onNone true with a refinement reference (issue exclusion).
export const noneOrAdmin = opt.pipe(Option.match({ onNone: Function.constTrue, onSome: isAdmin }))

// MUST NOT TRIGGER: identical constant booleans (false / false).
export const alwaysFalse = Option.match(opt, { onNone: () => false, onSome: () => false })

// MUST NOT TRIGGER: identical constant booleans (true / true) through Function helpers.
export const alwaysTrue = Option.match(opt, { onNone: constTrue, onSome: Function.constTrue })

// MUST NOT TRIGGER: onSome returns a truthy/falsy string, not a boolean (issue exclusion).
export const truthyName = Option.match(opt, { onNone: () => false, onSome: (u) => u.name })

// MUST NOT TRIGGER: onSome returns a number.
export const truthyAge = Option.match(opt, { onNone: () => false, onSome: (u) => u.age })

// MUST NOT TRIGGER: onSome returns `boolean | undefined`, which Predicate<A> does not accept.
export const maybeBoolean = Option.match(opt, {
  onNone: () => false,
  onSome: (u) => u.active || undefined
})

// MUST NOT TRIGGER: onSome returns `any`.
export const anyPredicate = Option.match(opt, {
  onNone: () => false,
  onSome: (u) => (u as any).flag
})

// MUST NOT TRIGGER: numeric constants are not booleans.
export const numericFold = Option.match(opt, { onNone: () => 0, onSome: () => 1 })

// MUST NOT TRIGGER: onNone is not a `false` literal (`!true`), even though it evaluates to false.
export const negatedLiteralNone = Option.match(opt, { onNone: () => !true, onSome: () => true })

// MUST NOT TRIGGER: onNone returns a variable, not a literal.
const no = false
export const variableNone = Option.match(opt, { onNone: () => no, onSome: () => true })

// MUST NOT TRIGGER: a local thunk typed as `() => boolean` is not Function.constFalse itself.
const falseLike: () => boolean = Function.constFalse
export const typedConstFalseAlias = Option.match(opt, { onNone: falseLike, onSome: (u) => u.active })

// MUST NOT TRIGGER: onSome is an identity on Option<boolean>; optionMatchToCombinator
// owns that shape (Option.getOrElse), so this rule stays silent.
export const identityBool = Option.match(optBool, { onNone: () => false, onSome: (b) => b })

// MUST NOT TRIGGER: Function.identity on Option<boolean> (optionMatchToCombinator's domain).
export const identityBoolHelper = Option.match(optBool, { onNone: constFalse, onSome: identity })

// MUST NOT TRIGGER: explicit type arguments (issue exclusion).
export const explicitTypeArguments = Option.match<User, boolean>(opt, {
  onNone: () => false,
  onSome: () => true
})

// MUST NOT TRIGGER: a return type annotation on a constant handler (issue exclusion).
export const annotatedNone = Option.match(opt, {
  onNone: (): boolean => false,
  onSome: () => true
})

// MUST NOT TRIGGER: a return type annotation on the constant onSome.
export const annotatedSomeConstant = Option.match(opt, {
  onNone: () => true,
  onSome: (): boolean => false
})

// MUST NOT TRIGGER: a type assertion on a constant handler (issue exclusion).
export const assertedNone = Option.match(opt, {
  onNone: () => false as boolean,
  onSome: () => true
})

// MUST NOT TRIGGER: `as const` on a constant handler (issue exclusion).
export const constAssertedSome = Option.match(opt, {
  onNone: () => false,
  onSome: () => true as const
})

// MUST NOT TRIGGER: `satisfies` on a constant handler (issue exclusion).
export const satisfiesNone = Option.match(opt, {
  onNone: () => true satisfies boolean,
  onSome: () => false
})

// MUST NOT TRIGGER: a widening parameter annotation on the predicate (issue exclusion):
// the element type is Admin, the annotation is User.
export const widenedParameter = Option.match(adminOpt, {
  onNone: () => false,
  onSome: (u: User) => u.active
})

// MUST NOT TRIGGER: curried application with an `unknown` parameter annotation (widening).
export const curriedUnknownParameter = Option.match({
  onNone: () => false,
  onSome: (u: unknown) => typeof u === "object"
})(opt)

// MUST NOT TRIGGER: curried application whose onSome is an inline arrow with an UNANNOTATED
// parameter. In the curried form the parameter is `unknown`; a data-first Option.exists
// would re-type it to the element type, changing the inferred predicate. Same guard as
// optionMatchToCombinator.
export const curriedUnannotated = Option.match({ onNone: () => false, onSome: (u) => typeof u === "object" })(opt)

// MUST NOT TRIGGER: a default parameter initializer changes Some(undefined) behavior
// (issue exclusion).
export const defaultParameterPredicate = Option.match(maybeUser, {
  onNone: () => false,
  onSome: (u = fallbackUser) => u.active
})

// MUST NOT TRIGGER: a default parameter on a constant onSome runs its initializer.
export const defaultParameterConstant = Option.match(maybeUser, {
  onNone: () => false,
  onSome: (u = fallbackUser) => true
})

// MUST NOT TRIGGER: a rest parameter on the predicate.
export const restParameterPredicate = Option.match(opt, {
  onNone: () => false,
  onSome: (...args: Array<User>) => args.length > 0
})

// MUST NOT TRIGGER: onNone has statements / side effects (issue exclusion).
export const sideEffectNone = Option.match(opt, {
  onNone: () => {
    sideEffect()
    return false
  },
  onSome: () => true
})

// MUST NOT TRIGGER: an ignored-parameter onSome with statements / side effects (issue exclusion).
export const sideEffectSome = Option.match(opt, {
  onNone: () => true,
  onSome: (_) => {
    sideEffect()
    return false
  }
})

// MUST NOT TRIGGER: the handlers are not an inline object literal.
const handlers = { onNone: () => false, onSome: (_: User) => true }
export const handlersVariable = Option.match(opt, handlers)

// MUST NOT TRIGGER: a spread in the handlers object.
export const spreadHandlers = Option.match(opt, { ...handlers })

// MUST NOT TRIGGER: method syntax handlers.
export const methodHandlers = Option.match(opt, {
  onNone() {
    return false
  },
  onSome() {
    return true
  }
})

// MUST NOT TRIGGER: an unapplied Option.match; the flow parser sees a zero-argument `call`
// step whose subject is the handlers object, so there is no Option being tested.
export const unappliedMatch = Option.match({ onNone: () => false, onSome: () => true })

// MUST NOT TRIGGER: lifting into Effect is optionMatchToFromOption's domain.
export const liftsToEffect = Option.match(opt, {
  onNone: () => Effect.succeed(false),
  onSome: () => Effect.succeed(true)
})

// MUST NOT TRIGGER: an unrelated `match` with the same surface shape.
const local = {
  match: <A, B, C>(value: A, cases: { onNone: () => B; onSome: (value: A) => C }): B | C => cases.onSome(value)
}
export const unrelatedMatch = local.match(1, { onNone: () => false, onSome: () => true })

// MUST NOT TRIGGER: already using the combinators.
export const alreadyIsSome = Option.isSome(opt)
export const alreadyIsNone = opt.pipe(Option.isNone)
export const alreadyExists = Option.exists(opt, (u) => u.active)
export const alreadyExistsPipe = pipe(opt, Option.exists(isAdmin))
