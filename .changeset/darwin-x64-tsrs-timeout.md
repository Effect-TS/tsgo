---
"@effect/tsgo": patch
---

CI: give the release build of tsrs for darwin-x64 180 minutes instead of 120, as the Windows builds have. On the `macos-26-intel` runner the build takes between 51 and 119 minutes, and the 0.75.0 release was not published because the build of tsrs 7.1.0-beta.tsrs9 was cancelled at the 2 hour limit.
