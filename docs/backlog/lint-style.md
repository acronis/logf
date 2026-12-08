---
worth: yes
added: 2026-12-08
---
# Enable linters that check the Go style guide

`.golangci.yml` runs only the default set. The parts of the Uber Go Style Guide that are mechanical can be checked by linters already in golangci-lint, which stops a contributor or an agent at `golangci-lint run` instead of at review. Rules that need judgment stay in `CONTRIBUTING.md`, see `agents-md.md`.

Candidates, with the findings each reported on main at 6a9766f when run alone:

| linter | what it checks | findings |
|---|---|---|
| `funcorder` | constructor right after its type, exported methods before unexported | 20 |
| `gochecknoglobals` | no mutable globals; `Err`-prefixed errors are allowed | 9 |
| `errname` | `ErrX` for sentinel errors, `xxxError` for error types | 0 |
| `errorlint` | `errors.Is`/`As` and `%w` instead of `==` and `%v` | 3 |
| `forcetypeassert` | type assertions without the ok check | 37 |
| `revive` (default rules) | naming, receivers, doc comments on exported names | 20 |
| `nolintlint` | every `//nolint` names its linter and says why | 0 |

`decorder` was tried too and reports nothing with its default settings.

Beyond the style guide, these fit logf too:

| linter | what it checks | findings |
|---|---|---|
| `testifylint` | testify used as intended: `ErrorIs`, `Len`, expected before actual | 100 |
| `modernize` | current Go: `min`/`max`, `range` over an int, `slices` | 48 |
| `gocritic`, `performance` tag | `hugeParam`, `rangeValCopy`: large values copied | 12 outside tests |
| `godoclint` | doc comments on the exported API | 4 |
| `perfsprint`, `prealloc`, `unconvert`, `nilnil`, `predeclared`, `misspell`, `govet` with `shadow` | small and cheap | not counted |

Most `hugeParam` findings are `Entry` (112 bytes) passed by value to `Handler.Handle`. That is a public API choice, as with `slog.Record`, so it needs an exclusion; otherwise the linter pushes toward a breaking change.

Not useful here: `bodyclose`, `noctx`, `sqlclosecheck` (no HTTP or SQL), `wrapcheck` (it would demand wrapping errors from the user's `io.Writer`), `gocyclo` and `nestif` (the encoders are branchy by nature, the thresholds would need constant tuning).

How to do it:

- After the open fix PRs are merged, so the reordering does not conflict with them.
- One commit per linter: enable it and fix or exclude what it reports.
- `forcetypeassert` and `revive` need their findings read first. Many are in tests, and some assertions are intended, such as `sync.Pool.Get().(*Buffer)`; those get a `//nolint` with a reason or a config exclusion rather than a runtime check on the hot path.
