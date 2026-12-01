---
"@effect/tsgo": patch
---

Release CI: a failed platform build no longer cancels the other builds of the release matrix (`fail-fast: false`). Most recent release failures were runner flakes on a single job (macOS runners not acquired, DNS failures while cloning or uploading, a slow darwin-x64 tsrs build hitting its 2h timeout), and fail-fast threw away hours of finished work on the other platforms. Now the rest of the matrix completes, so "Re-run failed jobs" only rebuilds what actually failed.
