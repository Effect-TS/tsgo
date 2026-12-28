---
"@effect/tsgo": minor
---

`preferBarrelImport` and `preferNamespaceImport` now also report re-exports that contradict the configured import style:

```ts
// "barrelImportPackages": ["effect"]
export * as Arr from "effect/Array" // use `export { Array as Arr } from "effect"`
export { empty } from "effect/HashMap"

// "namespaceImportPackages": ["effect"]
export { Effect } from "effect" // use `export * as Effect from "effect/Effect"`
```

Members of a module, such as `empty`, are reported without a replacement, because re-exporting their namespace instead would change the exported name. `export * from` is not reported.
