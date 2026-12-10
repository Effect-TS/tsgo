---
"@effect/tsgo": patch
---

Substitute `${configDir}` in plugin `overrides` `include` and `exclude` globs, the way TypeScript does for its own `include` and `exclude`. A shared base tsconfig can now scope an override to each extending package:

```jsonc
// tsconfig.base.json
{
  "compilerOptions": {
    "plugins": [{
      "name": "@effect/language-service",
      "diagnosticSeverity": { "processEnv": "error" },
      "overrides": [{
        "include": ["${configDir}/src/config.ts"],
        "options": { "diagnosticSeverity": { "processEnv": "off" } }
      }]
    }]
  }
}
```

Before, a spec starting with `${configDir}` never matched a file.
