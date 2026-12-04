---
"@effect/tsgo": patch
---

CI: run the heavy Go and Rust build/test jobs on namespace.so runners (`namespace-profile-linux-default`), as the Effect repository does: Validate, Validate tsrs, the Oxlint builds, the perf build and measure jobs, and Update Upstreams. Matrix generation, reports, comments, releases, the multi-OS Nix check and the Oxlint verify job stay on GitHub-hosted runners. On namespace runners, the setup action caches the pnpm store with `nscloud-cache-action`.
