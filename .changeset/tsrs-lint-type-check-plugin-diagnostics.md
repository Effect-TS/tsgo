---
"@effect/tsgo": patch
---

Report the Effect diagnostics of the tsconfig plugin again in Oxlint's type check on tsrs (`effect-tsgo vp check` from Vite+ 1.7, `--tsrs-lint`), as 0.74 did (#1171). Since 0.75.0, `tsrs --lint` skipped the Effect checker hooks, so a project relying on `typeCheck: true` and the `@effect/language-service` plugin got no Effect diagnostics and `vp check` passed:

```ts
// tsconfig.json: "plugins": [{ "name": "@effect/language-service" }]
// vite.config.ts: lint: { options: { typeAware: true, typeCheck: true } }
export const run = () => {
  Effect.log("floating")
  // x typescript(TS377001): This Effect value is neither yielded nor used in an assignment.
}
```

Projects that enable the `effecttsgo/*` Oxlint rules should keep `"diagnostics": false` in the plugin, as the Oxlint setup guide recommends, so the Effect rules do not run twice.
