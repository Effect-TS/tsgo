---
"@effect/tsgo": patch
---

`apiStabilityLeak` gives each member of a namespace re-export its own analysis budget. Before, all members of `export * as Ns from "./module"` shared one budget, so on a large module the later members could run out of it and miss their findings, depending on which files the checker had analyzed first.

```ts
// index.ts
export * as HttpClient from "./HttpClient.ts"
// now always reports `HttpClient` exposes `Classifier`, an experimental API,
// reached through `WithCircuitBreaker.Options`
```
