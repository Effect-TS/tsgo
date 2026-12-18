---
"@effect/tsgo": patch
---

CI: run the remaining CI jobs on namespace.so runners. Light jobs (matrix generation, the perf report and comment) use `namespace-profile-linux-small`, the perf measurements and the Oxlint verification `namespace-profile-linux-default`, and the Go test jobs (Validate, Update Upstreams) `namespace-profile-default` (4x16). Validate Nix runs on Namespace Linux amd64, Linux arm64 and macOS arm64 machines. The release workflow stays on GitHub-hosted runners, which npm provenance requires; the shared matrix workflow keeps `ubuntu-latest` unless a caller passes `runs-on`. The setup action caches the pnpm store with `nscloud-cache-action` only when the machine has a Namespace cache volume (`NSC_CACHE_PATH`), which raw `nscloud-*` labels lack.
