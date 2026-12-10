---
worth: later
added: 2026-12-08
---
# Add an llms.txt for code that uses logf

Coding agents increasingly write the code that calls logf. An `llms.txt` at the repo root gives them a compact usage guide: building a logger, `logf.With` and context fields, `FieldSource`, the router and `SlabWriter` setup, closing at shutdown, and the mistakes to avoid, such as passing a slice or map that is changed after the call. It is for users of the library, not for contributors, so it is separate from `CONTRIBUTING.md`. It has to be kept in step with the README and the examples, or it goes stale.

Unresolved: whether the agents that write code against logf read an `llms.txt` at all, which decides if it is worth keeping in step.
