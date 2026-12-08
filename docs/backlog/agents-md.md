---
worth: yes
added: 2026-12-08
---
# Add an AGENTS.md with the rules a change must follow

The repo has no written rules for contributors or coding agents. What a reviewer checks by habit has to be rediscovered on every change. A recent fix put an atomic load at the top of `router.Handle`, measured it as "within noise" and moved on; the same check fits on the failure path, after a write returns an error, where a successful write pays nothing. The measurement was not the missing step. The missing step was asking whether the work had to run on every entry.

What the file should say:

- **The hot path**: everything that runs per entry - Logger methods and `Logger.write`, `Handler.Handle` (router, context handler), the encoders, Bag field encoding, `SlabWriter.Write`.
- **Before adding work there** (a check, an atomic, a lock, an allocation, an interface call): ask whether it can run at Build time, at close time, or only after a failure. Prefer that even when the cost looks negligible. If it must stay, say why in the PR.
- **Measuring**: main against the branch, interleaved rounds, `benchstat`, as in `benchmarks/METHODOLOGY.md`. Report the rows the change touches plus `B/op` and `allocs/op`. "Within noise" means "below the resolution", so state the resolution.
- **Tests**: a regression test fails on main and passes on the branch; `go test -race ./...` and `golangci-lint run` pass; the caller tests need the checkout directory to be named `logf`.
- **Use after close panics on purpose.** Entries written at shutdown are the ones people look for, and an error on stderr is easy to miss. Do not replace the panic with a silent drop or a stderr message.

Possibly in the same change: tests with `testing.AllocsPerRun` that pin zero allocations on the main paths. They fail deterministically, without benchmarks or noise. They do not catch added time, only added allocations.
