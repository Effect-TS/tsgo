// refactor: 16:30-16:31, 24:32-24:33, 32:31-32:32, 40:33-40:34
import { identity, pipe } from "effect/Function"
import * as Option from "effect/Option"

interface WritableLike {
  write(chunk: unknown): boolean
}

// Shaped like Node's Readable: `pipe` takes a destination stream, not functions
declare class ReadableLike {
  pipe<T extends WritableLike>(destination: T, options?: { end?: boolean }): T
}
declare const readable: ReadableLike

// Should not offer "Rewrite as X.pipe": `readable.pipe(identity, Option.some)` does not compile
export const fromReadable = pipe(readable, identity, Option.some)

declare class SingleStepPipe {
  pipe<B>(f: (self: SingleStepPipe) => B): B
}
declare const singleStep: SingleStepPipe

// Should not offer "Rewrite as X.pipe": this `pipe` accepts one function but two are piped
export const fromSingleStep = pipe(singleStep, identity, Option.some)

declare class FunctionsPipe {
  pipe(...fns: Array<(a: any) => any>): unknown
}
declare const functions: FunctionsPipe

// Should offer "Rewrite as X.pipe": this `pipe` accepts any number of functions
export const fromFunctions = pipe(functions, identity, Option.some)

declare class ConstrainedPipe {
  pipe<F extends (a: any) => any, G extends (a: any) => any>(f: F, g: G): unknown
}
declare const constrained: ConstrainedPipe

// Should offer "Rewrite as X.pipe": the parameter constraints are function types
export const fromConstrained = pipe(constrained, identity, Option.some)
