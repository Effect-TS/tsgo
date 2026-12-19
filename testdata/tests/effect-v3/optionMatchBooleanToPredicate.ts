// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics optionMatchBooleanToPredicate:suggestion
import { Effect, Function, Option, Option as O, pipe, Predicate } from "effect"
import { constFalse, constTrue, identity } from "effect/Function"

interface User {
  readonly active: boolean
  readonly role: "member" | "admin"
  readonly name: string
}

interface Admin extends User {
  readonly role: "admin"
}

declare const opt: Option.Option<User>
declare const adminOpt: Option.Option<Admin>
declare const maybeUser: Option.Option<User | undefined>
declare const optBool: Option.Option<boolean>
declare const isAdmin: (u: User) => u is Admin
declare const isActive: Predicate.Predicate<User>
declare const fallbackUser: User
declare const sideEffect: () => void

// ---------------------------------------------------------------------------
// Option.isSome
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.isSome): data-first.
// Fix: Option.isSome(opt)
export const hasUser = Option.match(opt, { onNone: () => false, onSome: () => true })

// MUST TRIGGER (Option.isSome): pipeable step with Function.constFalse / Function.constTrue.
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

// MUST TRIGGER (Option.isSome): curried application.
// Fix: Option.isSome(opt)
export const hasUserCurried = Option.match({
  onNone: constFalse,
  onSome: constTrue
})(opt)

// MUST TRIGGER (Option.isSome): aliased Option namespace; the fix keeps the alias.
// Fix: O.isSome(opt)
export const hasUserAliased = O.match(opt, { onNone: () => false, onSome: () => true })

// ---------------------------------------------------------------------------
// Option.isNone
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.isNone): data-first.
// Fix: Option.isNone(opt)
export const missingUser = Option.match(opt, { onNone: () => true, onSome: () => false })

// MUST TRIGGER (Option.isNone): pipeable step with named helpers.
// Fix: opt.pipe(Option.isNone)
export const missingUserPipeable = opt.pipe(
  Option.match({
    onNone: constTrue,
    onSome: constFalse
  })
)

// MUST TRIGGER (Option.isNone): curried application with an ignored parameter.
// Fix: Option.isNone(opt)
export const missingUserCurried = Option.match({
  onNone: () => true,
  onSome: (_) => false
})(opt)

// ---------------------------------------------------------------------------
// Option.exists
// ---------------------------------------------------------------------------

// MUST TRIGGER (Option.exists): data-first with an inline predicate.
// Fix: Option.exists(opt, (u) => u.active)
export const hasActiveUser = Option.match(opt, { onNone: () => false, onSome: (u) => u.active })

// MUST TRIGGER (Option.exists): a refinement reference; the fixed result is a type predicate.
// Fix: Option.exists(opt, isAdmin)
export const hasAdmin = Option.match(opt, { onNone: () => false, onSome: isAdmin })

// MUST TRIGGER (Option.exists): pipeable step.
// Fix: opt.pipe(Option.exists((u) => u.role === "admin"))
export const hasAdminPipeable = opt.pipe(
  Option.match({
    onNone: () => false,
    onSome: (u) => u.role === "admin"
  })
)

// MUST TRIGGER (Option.exists): function pipe step with a Predicate-typed reference.
// Fix: pipe(opt, Option.exists(isActive))
export const hasActiveFunctionPipe = pipe(
  opt,
  Option.match({
    onNone: Function.constFalse,
    onSome: isActive
  })
)

// MUST TRIGGER (Option.exists): curried application; the curried Option.exists(pred)(opt)
// does not compile in v3 either (NoInfer<A>), so the fix is data-first.
// Fix: Option.exists(opt, (u: User) => u.active)
export const hasActiveUserCurried = Option.match({
  onNone: () => false,
  onSome: (u: User) => u.active
})(opt)

// MUST TRIGGER (Option.exists): curried application with a refinement reference; data-first fix.
// Fix: Option.exists(opt, isAdmin)
export const hasAdminCurried = Option.match({
  onNone: () => false,
  onSome: isAdmin
})(opt)

// MUST TRIGGER (Option.exists): inside Effect.fn.
// Fix: Option.exists(o, (u) => u.active)
export const checkActive = Effect.fn("checkActive")(function*(o: Option.Option<User>) {
  return Option.match(o, { onNone: () => false, onSome: (u) => u.active })
})

// ---------------------------------------------------------------------------
// MUST NOT TRIGGER
// ---------------------------------------------------------------------------

// MUST NOT TRIGGER: onNone true with a non-constant predicate (issue exclusion).
export const noneOrActive = Option.match(opt, { onNone: () => true, onSome: (u) => u.active })

// MUST NOT TRIGGER: identical constant booleans.
export const alwaysFalse = Option.match(opt, { onNone: () => false, onSome: () => false })

// MUST NOT TRIGGER: onSome returns a truthy/falsy string, not a boolean.
export const truthyName = Option.match(opt, { onNone: () => false, onSome: (u) => u.name })

// MUST NOT TRIGGER: onSome returns `boolean | undefined`.
export const maybeBoolean = Option.match(opt, {
  onNone: () => false,
  onSome: (u) => u.active || undefined
})

// MUST NOT TRIGGER: identity on Option<boolean> belongs to optionMatchToCombinator.
export const identityBool = Option.match(optBool, { onNone: constFalse, onSome: identity })

// MUST NOT TRIGGER: explicit type arguments.
export const explicitTypeArguments = Option.match<User, boolean>(opt, {
  onNone: () => false,
  onSome: () => true
})

// MUST NOT TRIGGER: type assertion on a constant handler.
export const assertedNone = Option.match(opt, {
  onNone: () => false as boolean,
  onSome: () => true
})

// MUST NOT TRIGGER: return type annotation on a constant handler.
export const annotatedSome = Option.match(opt, {
  onNone: () => true,
  onSome: (): boolean => false
})

// MUST NOT TRIGGER: widening parameter annotation (element type Admin, annotation User).
export const widenedParameter = Option.match(adminOpt, {
  onNone: () => false,
  onSome: (u: User) => u.active
})

// MUST NOT TRIGGER: curried application whose onSome is an inline arrow with an UNANNOTATED
// parameter. In the curried form the parameter is `unknown`; a data-first Option.exists
// would re-type it to the element type, changing the inferred predicate. Same guard as
// optionMatchToCombinator.
export const curriedUnannotated = Option.match({ onNone: () => false, onSome: (u) => typeof u === "object" })(opt)

// MUST NOT TRIGGER: default parameter initializer on onSome.
export const defaultParameterPredicate = Option.match(maybeUser, {
  onNone: () => false,
  onSome: (u = fallbackUser) => u.active
})

// MUST NOT TRIGGER: onNone with statements / side effects.
export const sideEffectNone = Option.match(opt, {
  onNone: () => {
    sideEffect()
    return false
  },
  onSome: () => true
})

// MUST NOT TRIGGER: lifting into Effect is a different rule's domain.
export const liftsToEffect = Option.match(opt, {
  onNone: () => Effect.succeed(false),
  onSome: () => Effect.succeed(true)
})

// MUST NOT TRIGGER: already using the combinators.
export const alreadyIsSome = Option.isSome(opt)
export const alreadyIsNone = opt.pipe(Option.isNone)
export const alreadyExists = Option.exists(opt, (u) => u.active)
