---
"@effect/tsgo": patch
---

`processEnv` and `processEnvInEffect` no longer report writes to `process.env`. Setting, defaulting, appending to or deleting a variable is not a configuration read, so these are left alone:

```ts
process.env.NODE_ENV = "production"
process.env.LOG_LEVEL ??= "info"
process.env.PATH += ":/opt/bin"
delete process.env.TEMP_TOKEN
```

Compound and logical assignments (`+=`, `??=`, `||=`) count as writes, whether or not the expression's value is used.

A read on the right-hand side of an assignment, such as `process.env.ORIGINAL` in `process.env.COPY = process.env.ORIGINAL`, is still reported.
