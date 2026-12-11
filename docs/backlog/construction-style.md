---
worth: yes
added: 2026-12-09
---
# One construction style across the public API

Every public type is built a little differently today, so a user learns a new pattern for each one:

| What | How it is built |
|---|---|
| Logger | two ways: `New(handler)`, or `NewLogger()` returning a `*LoggerBuilder`, finished with `Build()`, which returns no closer |
| Router | `NewRouter()` returns a `*RouterBuilder`; `Build()` returns `(Handler, func() error, error)`; routes take `RouteOption` (`Output`, `OutputCloser`) |
| JSON, text encoders | two styles each: a builder (`JSON()`, `Text()`) and a config struct (`NewJSONEncoder(cfg)`, `NewTextEncoder(cfg)`) |
| Error encoder | `NewErrorEncoder` is an exported variable holding a function: `NewErrorEncoder(cfg)`, plus a method on it, `NewErrorEncoder.Default()` |
| SlabWriter | `NewSlabWriter(w)` returns a `*SlabWriterBuilder`, finished with `Build()` |
| WriterSlot | functional options: `NewWriterSlot(WithSlotBuffer(n), WithSlotErrorWriter(w))` |
| Handlers | plain constructors with positional arguments: `NewSyncHandler(level, w, enc)`, `NewContextHandler(next, sources...)` |

A review of the v2 beta raised the same points:

- there are three ways to get JSON to stderr: `NewLogger().Build()`, `New(NewSyncHandler(...))` and `New(router)`;
- `LoggerBuilder` has both `Encoder` and `EncoderFrom`, and `EncoderFrom` keeps a mutable builder and runs it later;
- builders mutate their receiver and return the same pointer, so `b.Route(p)` and `b.Route(q)` from one base builder give aliases, not two variants;
- `RouteOption` exposes an unexported type in an exported signature, so users cannot write their own options;
- `RouterBuilder.err` is never set;
- invalid input is replaced with defaults instead of rejected, for example a negative slab size or count;
- the reviewers disagreed on the fix: one would keep config structs and drop the builders, the other would accept immutable value configuration, or builders only if they copy themselves or document a single owner.

The task is to pick one rule and apply it everywhere. A combination is fine if the rule for choosing is obvious, for example: plain constructors for required arguments, one optional style for the rest. The rule has to settle:

- builders, functional options or config structs, and which one where;
- if builders stay, whether a builder copies itself on each call or has a single owner, and a test that changing it after building does not change what was built;
- one shape for what construction returns, including the closer and the error (the router's `Build` returns all three today, the logger's returns neither);
- where validation happens: invalid levels, nil dependencies and negative sizes are errors at construction, and an omitted value is told apart from an invalid one.

This breaks the v2 beta API, so it should be done before the release. The pending `agents-md.md` item (not merged yet) says logf uses builders instead of functional options; update it to whatever this decides.
