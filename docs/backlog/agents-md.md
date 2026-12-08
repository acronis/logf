---
worth: yes
added: 2026-12-08
---
# Add a CONTRIBUTING.md and an AGENTS.md with the rules a change must follow

The repo has no written rules for contributors or coding agents. What a reviewer checks by habit has to be rediscovered on every change. A recent fix put an atomic load at the top of `router.Handle`, measured it as "within noise" and moved on; the same check fits on the failure path, after a write returns an error, where a successful write pays nothing. The measurement was not the missing step. The missing step was asking whether the work had to run on every entry.

Layout: the rules live in `CONTRIBUTING.md`, the usual place for them in an open-source project. `AGENTS.md` only points there, and `CLAUDE.md` is the single line `@AGENTS.md`. A rule written anywhere else is a copy that will drift.

Style base: Effective Go, plus the [Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) by reference rather than restated. It already covers the order inside a file ("Function Grouping and Ordering": types, consts and vars first, then exported functions, private helpers at the end) and how to declare errors callers match ("Error Types"). If the file also adopts "do not export global variables", it should exempt sentinel errors such as `ErrClosed`, which follow the standard library (`io.EOF`, `os.ErrClosed`).

What the logf-specific part should say:

- **The hot path**: everything that runs per entry - Logger methods and `Logger.write`, `Handler.Handle` (router, context handler), the encoders, Bag field encoding, `SlabWriter.Write`.
- **Before adding work there** (a check, an atomic, a lock, an allocation, an interface call): ask whether it can run at Build time, at close time, or only after a failure. Prefer that even when the cost looks negligible. If it must stay, say why in the PR.
- **Measuring**: build main and the branch once each and run them in interleaved rounds, then compare with `benchstat`. `benchmarks/METHODOLOGY.md` describes separate old and new runs with `-count=5`; on a loaded machine that mixes load drift into the difference, so the methodology should be updated to match. Report the rows the change touches plus `B/op` and `allocs/op`. "Within noise" means "below the resolution", so state the resolution.
- **Tests**: a regression test fails on main and passes on the branch; `go test -race ./...` and `golangci-lint run` pass; the caller tests need the checkout directory to be named `logf`.
- **Use after close is reported, not hidden** (after #11 is merged): a `SlabWriter` used after `Close` returns `ErrClosed` and reports it once to its error writer, which defaults to stderr. Entries written at shutdown are the ones people look for, so a change must not make such a loss silent again.
- **Pull requests**: one purpose per PR. When review changes the approach, remove the code and tests of the old one and rewrite the title, description and commit message to match the final diff.

Possibly in the same change: tests with `testing.AllocsPerRun` that pin zero allocations on the main paths. They fail deterministically, without benchmarks or noise. They do not catch added time, only added allocations.
