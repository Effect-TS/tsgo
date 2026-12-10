---
"@effect/tsgo": patch
---

Update the Effect dependencies to 4.2 (`effect`, `@effect/platform-node`, `@effect/platform-node-shared`, `@effect/vitest` 4.2.1).

Two detections that Effect 4.2 broke are fixed:

- Data-first dual calls are recognized again when only one overload declares type parameter defaults. Effect 4.2 added defaults to the data-first `Effect.catchTag` overload, so rules built on piping flows, such as `timeoutCatchTagToTimeoutOrElse` and `mapSomeCatchNoSuchElement`, missed data-first calls:

  ```ts
  Effect.catchTag(Effect.timeout(task, 1), "TimeoutError", () => Effect.succeed("fallback"))
  // ^^^^^^^^^^^^^ Use `Effect.timeoutOrElse` to handle this timeout directly.
  ```

- An installed package that lists `react` only in its `devDependencies` no longer marks the program as a React program. `effect` 4.2 does this, which made `missedPipeableOpportunity` treat every `use*` function as a React hook and skip it. `devDependencies` still count for the project's own `package.json`.

The npm package descriptions now mention TypeScript-Go, tsrs and Oxlint, and the platform packages say they hold prebuilt binaries for `@effect/tsgo`.
