// @filename: /repo/base.json
{
  "compilerOptions": {
    "plugins": [{
      "name": "@effect/language-service",
      "diagnosticSeverity": { "processEnv": "warning" },
      "overrides": [{
        "include": ["${configDir}/src/?*.ts"],
        "exclude": ["${configDir}/src/main.ts"],
        "options": { "diagnosticSeverity": { "processEnv": "error" } }
      }, {
        "include": ["${configDir}/src/config.ts"],
        "options": { "diagnosticSeverity": { "processEnv": "off" } }
      }]
    }]
  }
}

// @filename: /repo/packages/a/tsconfig.json
{ "extends": "../../base.json" }

// @filename: /repo/packages/a/src/config.ts
/// <reference types="node" />
// not reported: "${configDir}/src/config.ts" resolves against packages/a and turns processEnv off
export const port = process.env.PORT

// @filename: /repo/packages/a/src/main.ts
/// <reference types="node" />
// reported as a warning: "${configDir}/src/main.ts" is excluded from the error override
export const host = process.env.HOST

// @filename: /repo/packages/a/src/other.ts
/// <reference types="node" />
// reported as an error: matched by "${configDir}/src/?*.ts"
export const secret = process.env.SECRET
