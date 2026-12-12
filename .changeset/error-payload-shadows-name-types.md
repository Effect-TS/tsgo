---
"@effect/tsgo": patch
---

`errorPayloadShadowsName` now reads the payload from its type instead of the syntax, so it also reports a `name` field when the payload is declared away from the class: a payload interface or type alias, a fields constant, a spread, or a project helper over `Schema.TaggedError`. The diagnostic is now on the class's `extends` element, with related information pointing at each declaration of `name`, so a payload shared by several errors is reported once per error and still leads to the field.

```ts
interface ToolFailure { readonly name: string }
class ToolNotFound extends Data.TaggedError("ToolNotFound")<ToolFailure> {} // now reported on `Data.TaggedError(...)<ToolFailure>`, related to `name` in `ToolFailure`

const cookieFields = { name: Schema.String, domain: Schema.String }
class CookieWriteError extends Schema.TaggedError<CookieWriteError>()("CookieWriteError", cookieFields) {} // now reported

const AppError = <Self>() => Schema.TaggedError<Self>()
class EnvVarMissing extends AppError<EnvVarMissing>()("EnvVarMissing", { name: Schema.String }) {} // now reported
```
