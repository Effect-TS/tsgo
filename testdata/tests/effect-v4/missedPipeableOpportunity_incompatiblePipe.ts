// @filename: tsconfig.json
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "pipeableMinArgCount": 2
      }
    ]
  }
}

// @filename: missedPipeableOpportunity_incompatiblePipe.ts
// @effect-diagnostics missedPipeableOpportunity:warning
import { identity } from "effect/Function"
import * as Option from "effect/Option"

interface WritableLike {
  write(chunk: unknown): boolean
}

// Shaped like Node's Readable: `pipe` takes a destination stream, not functions
declare class ReadableLike {
  pipe<T extends WritableLike>(destination: T, options?: { end?: boolean }): T
}
declare const readable: ReadableLike

// Should not report: `readable.pipe(identity, Option.some)` does not compile
export const fromReadable = Option.some(identity(readable))

declare class NoArgsPipe {
  pipe(): unknown
}
declare const noArgs: NoArgsPipe

// Should not report: this `pipe` accepts no arguments
export const fromNoArgs = Option.some(identity(noArgs))

declare class SingleStepPipe {
  pipe<B>(f: (self: SingleStepPipe) => B): B
}
declare const singleStep: SingleStepPipe

// Should not report: this `pipe` accepts one function but the pipe would pass two
export const fromSingleStep = Option.some(identity(singleStep))

declare class FunctionsPipe {
  pipe(...fns: Array<(a: any) => any>): unknown
}
declare const functions: FunctionsPipe

// Should report: this `pipe` accepts any number of functions
export const fromFunctions = Option.some(identity(functions))

declare class ConstrainedPipe {
  pipe<F extends (a: any) => any, G extends (a: any) => any>(f: F, g: G): unknown
}
declare const constrained: ConstrainedPipe

// Should report: the parameter constraints are function types
export const fromConstrained = Option.some(identity(constrained))

declare class TwoStepPipe {
  pipe<B, C>(f: (self: TwoStepPipe) => B, g: (b: B) => C): C
}
declare const twoStep: TwoStepPipe

declare const holder: {
  wrap(value: unknown): string
}

// Should report: `holder.wrap` is a method, so it stays outside the pipe and
// this `pipe` only needs to accept the two piped steps, not all three
export const fromTwoStepWrapped = holder.wrap(Option.some(identity(twoStep)))
