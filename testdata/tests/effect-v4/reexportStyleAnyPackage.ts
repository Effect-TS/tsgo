// @filename: package.json
{ "name": "@effect/test-app", "version": "1.0.0" }

// @filename: tsconfig.json
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "barrelImportPackages": ["@acme/ui"],
        "namespaceImportPackages": ["@acme/kit"]
      }
    ]
  }
}

// @filename: node_modules/@acme/ui/package.json
{ "name": "@acme/ui", "version": "1.0.0", "types": "./dist/index.d.ts", "exports": { ".": { "types": "./dist/index.d.ts" }, "./*": { "types": "./dist/*.d.ts" } } }

// @filename: node_modules/@acme/ui/dist/index.d.ts
export * as Button from "./Button.js"
export * as Http from "./HttpClient.js"

// @filename: node_modules/@acme/ui/dist/Button.d.ts
export declare const make: (label: string) => string

// @filename: node_modules/@acme/ui/dist/HttpClient.d.ts
export declare const get: (url: string) => string

// @filename: node_modules/@acme/ui/dist/Hidden.d.ts
export declare const secret: string

// @filename: node_modules/@acme/kit/package.json
{ "name": "@acme/kit", "version": "1.0.0", "types": "./dist/index.d.ts", "exports": { ".": { "types": "./dist/index.d.ts" }, "./*": { "types": "./dist/*.d.ts" } } }

// @filename: node_modules/@acme/kit/dist/index.d.ts
export * as Dialog from "./Dialog.js"
export type * as Theme from "./Theme.js"
export type * as Legacy from "./Legacy.js" with { "resolution-mode": "require" }

// @filename: node_modules/@acme/kit/dist/Dialog.d.ts
export declare const open: () => void

// @filename: node_modules/@acme/kit/dist/Theme.d.ts
export interface Theme { name: string }

// @filename: node_modules/@acme/kit/dist/Legacy.d.ts
export interface Legacy { name: string }

// @filename: test.ts
// @effect-diagnostics *:off
// @effect-diagnostics reexportBarrelImport:warning
// @effect-diagnostics reexportNamespaceImport:warning

// reported by reexportBarrelImport: the barrel forwards HttpClient as Http
export * as Http from "@acme/ui/HttpClient"
// reported by reexportBarrelImport without a replacement: the attributes are for this module
export type * as Button from "@acme/ui/Button" with { "resolution-mode": "require" }
// not reported: no barrel forwards Hidden
export * as Hidden from "@acme/ui/Hidden"

// reported by reexportNamespaceImport: type-only because the barrel forwards it as a type
export { Theme } from "@acme/kit"
// reported by reexportNamespaceImport without a replacement: the barrel forwards it with attributes
export type { Legacy } from "@acme/kit"
// reported by reexportNamespaceImport without a replacement: the attributes are for this module
export type { Dialog } from "@acme/kit" with { "resolution-mode": "require" }
