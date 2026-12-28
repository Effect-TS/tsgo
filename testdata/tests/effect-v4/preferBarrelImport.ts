// @filename: package.json
{ "name": "@effect/test-app", "version": "1.0.0" }

// @filename: tsconfig.json
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "barrelImportPackages": ["effect"]
      }
    ]
  }
}

// @filename: test.ts
// @effect-diagnostics *:off
// @effect-diagnostics preferBarrelImport:warning

// reported: namespace import of a module
import * as Record from "effect/Record"
import * as O from "effect/Option"
import type * as Sch from "effect/Schema"
import * as HttpClient from "effect/http/HttpClient"

// reported once per declaration: named imports from a module
import { map, filter } from "effect/Array"
import type { Duration } from "effect/Duration"
import { make as makeClock } from "effect/testing/TestClock"

// not reported: imports from a barrel
import { Effect, pipe } from "effect"
import { TestClock } from "effect/testing"
import * as Http from "effect/http"

// not reported: side-effect imports
import "effect/Order"

// not reported: packages outside barrelImportPackages
import * as VitestUtils from "@effect/vitest/utils"

export const usages = [Record, O, HttpClient, map, filter, makeClock, Effect, pipe, TestClock, Http, VitestUtils]
export type Usages = [Sch.Top, Duration]

// @filename: reexports.ts
// @effect-diagnostics *:off
// @effect-diagnostics preferBarrelImport:warning

// reported: namespace re-export of a module
export * as Record from "effect/Record"
export * as Arr from "effect/Array"
export type * as Sch from "effect/Schema"
export * as HttpClient from "effect/http/HttpClient"
export * as "quoted name" from "effect/Order"

// reported once per declaration, without a replacement: the barrel forwards no members
export { empty, make as makeHashMap } from "effect/HashMap"
export type { Duration } from "effect/Duration"

// not reported: re-exports from a barrel
export { Effect, pipe } from "effect"
export * as Http from "effect/http"

// not reported: no names are exported
export {} from "effect/Equal"

// not reported: `export *` has no barrel form
export * from "effect/Option"

// not reported: packages outside barrelImportPackages
export * as VitestUtils from "@effect/vitest/utils"

// not reported: exports without a module
const local = 1
export { local }
