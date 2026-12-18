---
"@effect/tsgo": patch
---

CI: run the remaining CI jobs on namespace.so runners. Light jobs (matrix generation, the perf report and comment) use `namespace-profile-linux-small`, the perf measurements and the Oxlint verification `namespace-profile-linux-default`, and the Go test jobs (Validate, Update Upstreams) `namespace-profile-default` (4x16). Validate Nix runs on `namespace-profile-linux-default` (Linux amd64), `namespace-profile-linux-arm-default` (Linux arm64) and `namespace-profile-macos-default` (macOS arm64). The release workflow stays on GitHub-hosted runners, which npm provenance requires; the shared matrix workflow keeps `ubuntu-latest` unless a caller passes `runs-on`. The setup action caches the pnpm store with `nscloud-cache-action` only when the machine has a Namespace cache volume (`NSC_CACHE_PATH`), which raw `nscloud-*` labels and profiles without caching lack.
