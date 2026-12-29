---
"@effect/tsgo": minor
---

Add the `reexportBarrelImport` and `reexportNamespaceImport` style rules, off by default. They report re-exports that contradict the configured import style, as `preferBarrelImport` and `preferNamespaceImport` do for imports:

```ts
// reexportBarrelImport, with "barrelImportPackages": ["effect"]
export * as Arr from "effect/Array" // use `export { Array as Arr } from "effect"`
export { empty } from "effect/HashMap"

// reexportNamespaceImport, with "namespaceImportPackages": ["effect"]
export { Effect } from "effect" // use `export * as Effect from "effect/Effect"`
```

Members of a module, such as `empty`, are reported without a replacement, because re-exporting their namespace instead would change the exported name. `export * from` is not reported.
