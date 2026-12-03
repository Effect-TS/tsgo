---
"@effect/tsgo": patch
---

Speed up the Oxlint type-aware pass (`--tsrs-lint` and the tsgolint mode) when many Effect rules are enabled. Each Effect rule runs as its own Oxlint rule, and before this change every rule redid the per-file setup: resolving the plugin options and overrides, and scanning the whole file for `@effect-diagnostics` directives. That setup is now prepared once per file and shared by all Effect rules, and files without any `@effect-diagnostics` comment skip the directive scan entirely (this also helps the tsc and language-service paths).

With all Effect rules at `error`, tsrs CPU time drops by about 37-42% on t3code, opencode and the Effect monorepo, with identical diagnostics (#1104).
