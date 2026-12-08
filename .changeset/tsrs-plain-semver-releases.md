---
"@effect/tsgo": patch
---

CI: the Update Upstreams workflow accepts tsrs releases published as plain semver versions. tsrs 7.1.0-rc.1 (which ports TypeScript 7.1.1-rc) no longer spells the ported TypeScript version out in its npm version, so `repoctl upstream update` rejected it and the nightly run failed. The ported TypeScript now comes from the tag's Cargo.toml metadata, and these releases sort after the `<TypeScript>.tsrs<N>` ones (7.1.0-beta.tsrs9 < 7.1.0-rc.1). The workflow's timeout goes from 30 to 60 minutes.
