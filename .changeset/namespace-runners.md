---
"@effect/tsgo": patch
---

CI: run the heavy Rust and compile jobs on namespace.so runners (`namespace-profile-linux-default`), as the Effect repository does: Validate tsrs, the Oxlint builds and the perf build. Jobs that run the Go test suite (Validate, Update Upstreams) stay on GitHub-hosted runners, since `internal/effecttest` peaks near 8GB and does not fit the profile's 4x8 machine. On namespace runners, the setup action caches the pnpm store with `nscloud-cache-action`.
