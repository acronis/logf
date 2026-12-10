---
worth: yes
where: textencoder.go:190
added: 2026-12-10
---
# The text encoder's JSON helper keeps state behind an interface it does not need

The text encoder writes nested values (`Object`, `Array`, `Any` with a map or a struct) as JSON through a JSON encoder it holds in `jsonTEF`. Using JSON there is fine, the problem is how the helper is held:

- the JSON encoder remembers the buffer it writes to (`TypeEncoder(buf)` stores it), so one instance must never be used by two goroutines at the same time. Sharing it was the text encoder data race fixed in #16, and the fix, a copy per clone, still leaves the trap for the next change that shares it again;
- the field is typed as `TypeEncoderFactory`, but the field paths and cloning need the concrete type: `.(*jsonEncoder).encodeAny(v)`, `.(Encoder).Clone().(TypeEncoderFactory)`. The interface hides the dependency and adds type assertions without abstracting anything.

Hold the helper as a concrete `jsonEncoder` value owned by each text encoder clone, or call a function that takes the buffer as an argument and keeps nothing. Either way there is nothing left to share, and the type assertions go away. Output does not change.

Not part of this item: `Group` is written as `g.k=v` and `Object` as `o={...}` in the same line. Changing that changes the output people may parse and needs its own decision.
