// @filename: tsconfig.json
{
  "compilerOptions": {
    "plugins": [
      {
        "name": "@effect/language-service",
        "pipeableMinArgCount": 2
      }
    ]
  }
}

// @filename: /node_modules/ui-lib/package.json
{ "name": "ui-lib", "version": "1.0.0", "types": "index.d.ts", "devDependencies": { "react": "^19.0.0" } }

// @filename: /node_modules/ui-lib/index.d.ts
export declare const label: string

// @filename: missedPipeableOpportunity_hooksWithoutReact.ts
// @effect-diagnostics missedPipeableOpportunity:warning
import { Effect } from "effect"
// an installed package's devDependencies do not make the program reference React
import { label } from "ui-lib"

declare function useEffectValue<A>(effect: Effect.Effect<A>): A

// should trigger: the program does not reference React, so `use*` names are not hooks
export const a = useEffectValue(Effect.asVoid(Effect.succeed(1)))
export const b = label
