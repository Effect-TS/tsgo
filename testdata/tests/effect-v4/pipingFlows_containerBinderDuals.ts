// Duals whose pipeable overload is generic over the container, as in
// `<S extends Iterable<any>>(n: number): (self: S) => With<S, Infer<S>>`, while
// the data-first overload is generic over its elements. They pair only when the
// pipeable overload, instantiated with the data-first parameter types, becomes
// the data-first overload.
import * as Arr from "effect/Array"
import * as Chunk from "effect/Chunk"

declare const chunk: Chunk.Chunk<number>
declare const nonEmpty: Arr.NonEmptyReadonlyArray<number>
type Infer<S extends Iterable<any>> = S extends Iterable<infer A> ? A : never
type With<S extends Iterable<any>, A> = S extends readonly [any, ...Array<any>] ? [A, ...Array<A>] : Array<A>
declare const xs: Array<number>
// Local duals of the same shape.
declare function taken<S extends Iterable<any>>(n: number): (self: S) => With<S, Infer<S>>
declare function taken<A>(self: Iterable<A>, n: number): Array<A>
export const takenResult = taken(xs, 1)
declare function mapped<S extends Iterable<any>, B>(f: (a: Infer<S>) => B): (self: S) => With<S, B>
declare function mapped<A, B>(self: Iterable<A>, f: (a: A) => B): Array<B>
export const mappedResult = mapped(xs, (n) => String(n))

// Effect's own duals.
export const flatMap = Arr.flatMap(xs, (n) => [n, n])
export const flatMapNonEmpty = Arr.flatMap(nonEmpty, (n): Arr.NonEmptyArray<number> => [n])
export const map = Arr.map(xs, String)
export const appendAll = Arr.appendAll(xs, xs)
export const chunkMap = Chunk.map(chunk, String)
export const chunkFlatMap = Chunk.flatMap(chunk, (n) => Chunk.of(n))
export const curried = Arr.flatMap((n: number) => [n, n])(xs)

// Everything below stays unmatched: the overloads are not two forms of one dual.

// The result keeps the input element, as Array.chop's pipeable overload does.
declare function inputResult<S extends Iterable<any>, B>(f: (a: Infer<S>) => B): (self: S) => With<S, Infer<S>>
declare function inputResult<A, B>(self: Iterable<A>, f: (a: A) => B): Array<B>
export const inputResultCall = inputResult(xs, (n) => String(n))
// Callback takes something else.
declare function containerCallback<S extends Iterable<any>, B>(f: (a: S) => B): (self: S) => With<S, B>
declare function containerCallback<A, B>(self: Iterable<A>, f: (a: A) => B): Array<B>
export const containerCallbackResult = containerCallback(xs, (n) => String(n))
// Any in the pipeable form.
declare function anyArgument<S extends Iterable<any>>(n: any): (self: S) => With<S, Infer<S>>
declare function anyArgument<A>(self: Iterable<A>, n: number): Array<A>
export const anyArgumentResult = anyArgument(xs, 1)
// Result any / unknown.
declare function anyResult<S extends Iterable<any>>(n: number): (self: S) => any
declare function anyResult<A>(self: Iterable<A>, n: number): Array<A>
export const anyResultResult = anyResult(xs, 1)
// Constraint the data-first subject does not satisfy.
declare function otherConstraint<S extends ReadonlySet<any>>(n: number): (self: S) => number
declare function otherConstraint<A>(self: Iterable<A>, n: number): number
export const otherConstraintResult = otherConstraint(xs, 1)
// The subject is not named self.
declare function unnamedSubject<S extends Iterable<any>>(n: number): (input: S) => With<S, Infer<S>>
declare function unnamedSubject<A>(self: Iterable<A>, n: number): Array<A>
export const unnamedSubjectResult = unnamedSubject(xs, 1)
// Optional subject argument.
declare function optionalArgument<S extends Iterable<any>>(n?: number): (self: S) => With<S, Infer<S>>
declare function optionalArgument<A>(self: Iterable<A>, n: number): Array<A>
export const optionalArgumentResult = optionalArgument(xs, 1)
// Different container.
declare function otherContainer<S extends Iterable<any>>(n: number): (self: S) => Set<Infer<S>>
declare function otherContainer<A>(self: Iterable<A>, n: number): Array<A>
export const otherContainerResult = otherContainer(xs, 1)
// One binder used twice for different types.
declare function sharedBinder<S extends Iterable<any>>(that: S): (self: S) => Array<Infer<S>>
declare function sharedBinder<A, B>(self: Iterable<A>, that: Iterable<B>): Array<A | B>
export const sharedBinderResult = sharedBinder(xs, ["a"])
// Result narrower than data-first.
declare function subjectResult<S extends Iterable<any>>(n: number): (self: S) => S
declare function subjectResult<A>(self: Iterable<A>, n: number): Array<A>
export const subjectResultResult = subjectResult(xs, 1)
// Swapped roles: the factory takes the subject.
declare function swappedRoles<S extends Iterable<any>, T extends Iterable<any>>(self: S): (that: T) => Array<Infer<S> | Infer<T>>
declare function swappedRoles<A, B>(self: Iterable<A>, that: Iterable<B>): Array<A | B>
export const swappedRolesResult = swappedRoles(xs, ["a"])
// Structurally equal but different containers.
interface Left<A> { readonly value: A }
interface Right<A> { readonly value: A }
declare function sameStructure<S extends Left<any>>(n: number): (self: S) => S extends Left<infer A> ? Right<A> : never
declare function sameStructure<A>(self: Left<A>, n: number): Left<A>
declare const lb: Left<number>
export const sameStructureResult = sameStructure(lb, 1)
// Callback maps to another type only in the pipeable form.
declare function splitBinder<S extends Iterable<any>, U, V>(u: U, v: V): (self: S) => With<S, U | V>
declare function splitBinder<A, T>(self: Iterable<A>, u: T, v: T): Array<T>
export const splitBinderResult = splitBinder(xs, 1, 2)
