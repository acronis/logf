---
worth: yes
where: slabwriter.go:401
added: 2026-12-17
---
# SlabWriter Stats under-counts drops and over-counts slabs

Two counters in `Stats()` are off.

- **`Dropped` is lower than the real loss.** In drop mode `Write` increments `msgCount` for the incoming message before an early swap, then a successful `swapSlab` resets `msgCount` to 0 (`slabwriter.go:401`) although that message goes into the fresh slab. Every slab that starts with a swap counts one message short, so when it is dropped later, `Dropped` misses one. Measured with 100,000 messages and two slabs: 2,419 lost, 2,360 reported. Keep the in-flight message's count after the swap.
- **`TotalSlabs` is one too high.** It returns `cap(sb.full)` (`slabwriter.go:369`), and `full` is created with `slabCount+1` for the occasional oversized message. A writer with 4 slabs reports 5. Report `cap(sb.pool)`.

Not checked by a test, only read in the code: `writeOversized` in drop mode never undoes the `msgCount` increment from `Write`, so an oversized message may be counted twice or inflate the next dropped slab's count. Look at it while fixing the first point.
