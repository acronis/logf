---
worth: yes
where: slabwriter.go:384
added: 2026-12-17
---
# SlabWriter with one slab and DropOnFull drops every message

`NewSlabWriter(w).SlabCount(1).DropOnFull().Build()` delivers only the last partial slab, the one `Close` sends. Everything before it is dropped, however fast the destination is.

- `Build` fills the pool and takes one slab as `current` (`slabwriter.go:266`). With one slab the pool is now empty.
- In drop mode `swapSlab` first tries a non-blocking receive from the pool. The pool is empty, so it counts the slab as dropped and reuses it. Nothing reaches `full`, the I/O goroutine never returns a slab to the pool, and the pool stays empty for the writer's whole life.
- `Flush` has the same path and ignores the `swapSlab` result (`slabwriter.go:323`), so it silently drops the buffered data as well.

Measured: 100,000 messages of 100 bytes into 4 KB slabs. With an instant writer 1 message is delivered, `Stats().Dropped` is 99,999. The same writer in blocking mode delivers all of them, and so does drop mode with two slabs at a moderate rate. Two slabs are enough; only one is broken.

Neither the `SlabCount` nor the `DropOnFull` doc warns about it, `Build` accepts 1, and no test builds a one-slab drop-mode writer (the drop-mode tests use 2).

Fix: either raise the count to 2 in `Build` when `DropOnFull` is set and say so in the doc, or stop taking `current` out of the pool count so a single slab works. Add a regression test that writes many messages through a one-slab drop-mode writer and checks that they arrive.
