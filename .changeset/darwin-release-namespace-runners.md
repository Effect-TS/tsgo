---
"@effect/tsgo": patch
---

Build the macOS release binaries of Oxlint (`darwin-arm64` and `darwin-x64`) and of tsrs for `darwin-arm64` on Namespace runners instead of GitHub's `macos-latest`, which often never assigned a runner and left releases unpublished. tsrs for `darwin-x64` still builds on GitHub's Intel runner, and packages are still published from a GitHub-hosted runner with npm provenance.
