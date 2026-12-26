---
"@effect/tsgo": patch
---

Fix a false positive in `unnecessaryTypeofType` when a schema class is missing optional fields exposed by its `Type` property. The rule now requires the query and the named type to have the same property names before suggesting a replacement.

```ts
import { Schema } from "effect"

class Options extends Schema.Struct({ verbose: Schema.optionalKey(Schema.Boolean) }) {}

export const read = (options: typeof Options.Type) => options.verbose
```

The rule now leaves `typeof Options.Type` in place so `verbose` stays accessible.
