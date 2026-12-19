---
"@effect/tsgo": minor
---

Add the `optionMatchBooleanToPredicate` diagnostic in `style` (Effect v3 and v4, default severity suggestion). It reports `Option.match` calls that only fold an `Option` to booleans and suggests `Option.isSome` (`onNone: () => false`, `onSome: () => true`), `Option.isNone` (`onNone: () => true`, `onSome: () => false`) or `Option.exists` (`onNone: () => false` with a boolean predicate or refinement as `onSome`). `Function.constTrue` and `Function.constFalse` count as constant handlers.

```ts
Option.match(opt, { onNone: () => false, onSome: () => true }) // Option.isSome(opt)
opt.pipe(Option.match({ onNone: constFalse, onSome: isAdmin })) // opt.pipe(Option.exists(isAdmin))
Option.match({ onNone: () => false, onSome: (u: User) => u.active })(opt) // Option.exists(opt, (u: User) => u.active)
```

It works in every spelling: data-first, `pipe`, `.pipe` and curried. The curried `Option.exists(predicate)(opt)` does not type-check, so a curried step is fixed to the data-first `Option.exists(opt, predicate)`; that fix is offered only when `onSome` is an arrow function, a function expression, an identifier or a property access chain, since any other predicate expression would then be evaluated after the input. A named `import { match } from "effect/Option"` is reported without a fix.

Unlike the `Option.match` fold, the suggested combinators return type predicates (`Option.exists` only with a refinement), so after the fix an inferred function return type and its `.d.ts` output narrow, as do the results of filters such as `Array.filter`.

It skips `onNone: () => true` with a predicate (no single combinator expresses it), identical constants, `onSome` handlers that do not return a boolean, explicit type arguments, handler objects with anything besides the `onNone` and `onSome` properties, constant handlers with an annotation, assertion, `satisfies` or statements, predicates with a default or rest parameter or a parameter annotation other than the element type, curried arrow or function-expression predicates whose parameter is `unknown` or `any`, and identity `onSome` handlers, which `optionMatchToCombinator` reports as `Option.getOrElse`.
