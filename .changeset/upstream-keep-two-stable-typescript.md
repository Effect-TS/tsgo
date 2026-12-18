---
"@effect/tsgo": patch
---

`repoctl upstream update` keeps the two latest stable TypeScript minors: next to `typescript@latest` it also records the newest stable release of the previous minor line, without a tag. With `typescript@latest` at `7.1.2`, `_packages/tsgo/upstream.json` records both `7.0.2` and `7.1.2`, so both get built, packaged and tested.
