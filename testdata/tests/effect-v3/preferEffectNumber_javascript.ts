// @filename: tsconfig.json
{
  "compilerOptions": {
    "allowJs": true,
    "checkJs": true,
    "noEmit": true,
    "skipLibCheck": true,
    "plugins": [
      {
        "name": "@effect/language-service",
        "ignoreEffectErrorsInTscExitCode": true,
        "skipDisabledOptimization": true,
        "diagnosticSeverity": {
          "experimentalApiUsage": "off",
          "unstableApiUsage": "off",
          "apiStabilityLeak": "off"
        }
      }
    ]
  }
}

// @filename: invalid.js
// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import * as Num from "effect/Number"

// In JavaScript, untyped parameters may be numeric strings, which subtraction and
// comparison coerce, or bigints: every rewrite here is a suggestion only, never a fix.
const values = [3, 1, 2]
const score = 50

// MUST TRIGGER (order), suggestion only: values.sort(Num.Order)
export const sorted = values.sort((a, b) => a - b)
// MUST TRIGGER (increment), suggestion only: values.map(Num.increment)
export const incremented = values.map((n) => n + 1)
// MUST TRIGGER (decrement), suggestion only: [2n, 1n].map(Num.decrement)
export const decremented = [2n, 1n].map((n) => --n)
// MUST TRIGGER (between), suggestion only: Num.between(score, { minimum: 0, maximum: 100 })
export const inRange = score >= 0 && score <= 100

// @filename: valid.js
// @effect-v3
// @effect-diagnostics *:off
// @effect-diagnostics preferEffectNumber:warning
import * as Num from "effect/Number"

// MUST NOT TRIGGER: already Effect
export const total = Num.sum(1, 2)
