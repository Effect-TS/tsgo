---
"@effect/tsgo": patch
---

Preserve data-first calls with a union containing an empty array inferred as `never[]` when looking for pipeable opportunities. Currying these calls can make downstream array callbacks receive `never`.
