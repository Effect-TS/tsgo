// @filename: package.json
{ "name": "@effect/test-app", "version": "1.0.0" }

// @filename: tsconfig.json
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "namespaceImportPackages": ["effect"]
      }
    ]
  }
}

// @filename: test.ts
// @effect-diagnostics *:off
// @effect-diagnostics reexportNamespaceImport:warning

// reported: namespace re-exported by the barrel
export { Effect } from "effect"
export { Predicate as P, Stream as "quoted name" } from "effect"
export { HttpClient } from "effect/http"

// reported: type-only re-exports
export type { Layer } from "effect"
export { type Context } from "effect"

// reported without a replacement: a namespace re-export would change the exported name
export { map } from "effect/Array"
export { some as makeSome } from "effect/Option"

// not reported: named re-export with topLevelNamedReexports "ignore"
export { pipe } from "effect"

// not reported: already namespace re-exports
export * as Duration from "effect/Duration"
export * from "effect/Schedule"

// not reported: packages outside namespaceImportPackages
export { it } from "@effect/vitest"

// not reported: exports without a module
const local = 1
export { local }
