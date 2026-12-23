// @effect-diagnostics *:off
// @effect-diagnostics missingPipeableSignature:warning
type Infer<S extends Iterable<any>> = S extends Iterable<infer A> ? A : never
type With<S extends Iterable<any>, A> = S extends readonly [any, ...Array<any>] ? [A, ...Array<A>] : Array<A>

// The pipeable overload is generic over the container.
export const valid: {
  <S extends Iterable<any>, B>(f: (a: Infer<S>) => B): (self: S) => With<S, B>
  <A, B>(self: Iterable<A>, f: (a: A) => B): Array<B>
} = null as any

// The curried overload returns the input elements, so it is not the pipeable form.
export const otherResult: {
  <S extends Iterable<any>, B>(f: (a: Infer<S>) => B): (self: S) => With<S, Infer<S>>
  <A, B>(self: Iterable<A>, f: (a: A) => B): Array<B>
} = null as any
