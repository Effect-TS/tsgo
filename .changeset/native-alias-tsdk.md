---
"@effect/tsgo": patch
---

Point VS Code at the detected native TypeScript in `effect-tsgo setup`. When setup detects `@typescript/native` as the project's native TypeScript, the VS Code settings it adds are now `"js/ts.tsdk.path": "./node_modules/@typescript/native/bin"` and `"js/ts.tsdk.additionalLocations": ["./node_modules/@typescript/native/bin"]` instead of the `./node_modules/typescript/bin` path. Settings that already have these keys are left as they are, so change them by hand if an earlier run wrote the old path.
