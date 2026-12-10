---
"@effect/tsgo": minor
---

Add the opt-in `noStaticLayerOnService` diagnostic in `style`. It reports Effect layers stored as static members of service classes (`Context.Service`, `Context.Tag`, `Effect.Tag`, `Effect.Service`). Bundlers cannot tree-shake a single static member, so such a layer and its imports ship wherever the service class is imported.

```ts
class UserRepo extends Context.Service<UserRepo, { ... }>()("UserRepo") {
  static Test = Layer.succeed(this, { ... }) // reported: move it to `export const UserRepoTest = ...`
}
```

It reports static properties whose value is a Layer, static properties holding a function that returns a Layer, and static methods or getters that return a Layer. The rule defaults to off and supports Effect v3 and v4. Only suppression quick fixes are available.
