---
"@effect/tsgo": minor
---

Add the `emptySchemaStructInTool` diagnostic in `correctness` (Effect v4, default severity suggestion). It reports `Schema.Struct({})` used as the `parameters` of `Tool.make` or `Tool.dynamic` from Effect's AI Tool module, which breaks structured-output schema generation for some providers.

```ts
import { Schema } from "effect"
import { Tool } from "effect/ai"

export const GetTime = Tool.make("GetTime", {
  parameters: Schema.Struct({}), // reported
  success: Schema.String
})
```

A quick fix replaces the empty struct with `Tool.EmptyParams`, reusing the qualifier of the call (`Tool`, an aliased namespace such as `AiTool`, or `Ai.Tool`). When the constructor is imported by name and has no qualifier to reuse, only the suppression quick fixes are offered.
