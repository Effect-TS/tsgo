---
"@effect/tsgo": patch
---

Remove the unused `git fetch --quiet --depth 50 --tags` call from `prepareTsgolintComponent` (`_tools/repoctl/src/oxlint.ts`). `cloneSubmodules` already checks out the pinned `tsgolint` commit (fetching it first if missing locally); the extra tag fetch was left behind after `#504` replaced `git describe --tags --always` with `npm view` (later removed in `#546`) and caused `fatal: shallow file has changed since we read it` failures during `oxlint-tsgolint` release setup.
