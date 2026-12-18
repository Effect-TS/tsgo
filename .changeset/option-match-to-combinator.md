---
"@effect/tsgo": minor
---

Add the `optionMatchToCombinator` diagnostic in `style` (Effect v3 and v4, default severity suggestion). It reports `Option.match` calls whose `onSome` handler returns the value unchanged and suggests the matching combinator: `Option.getOrNull` for `() => null`, `Option.getOrUndefined` for `() => undefined`, `Option.getOrElse` for any other fallback, and `Option.toArray` for `onNone: () => []` with `onSome: (x) => [x]`.

```ts
Option.match(opt, { onNone: () => null, onSome: (x) => x }) // Option.getOrNull(opt)
opt.pipe(Option.match({ onNone: fallback, onSome: identity })) // opt.pipe(Option.getOrElse(fallback))
```

It works in every spelling: data-first, `pipe`, `.pipe` and curried. It skips explicit type arguments, handler objects with anything besides the `onNone` and `onSome` properties (such as a spread), annotated, asserted or transforming handlers, curried arrow handlers whose inferred type is `unknown`, `Option.toArray` candidates whose array literals a tuple contextual type turns into tuples, and `Option.getOrElse` candidates whose result can be contextually typed: a contextual type on the result, a pipe step followed by later steps, or a pipe with explicit type arguments (the data-last `Option.getOrElse` does not see that type, so a literal, tuple or discriminated fallback could stop type-checking). The quick fix replaces the `Option.match` step with the combinator and keeps the module qualifier.
