---
worth: later
added: 2026-12-08
---
# Reconfigure a running logger, for example on config reload

Unresolved: whether anyone needs it. Level changes are already covered by `MutableLevel`; this is about changing outputs, encoders and routes without rebuilding the loggers the application has handed around. Decide once there is a real request.

A possible shape, so the idea is not rethought from scratch:

- **Swap the topology, do not close it.** A root `Handler` holds an `atomic.Pointer` to the current router; a reload builds a new router and swaps the pointer. All loggers derived by `With` share that handler, so none is rebuilt. The old router owns nothing and is left to the GC, so a `Handle` still running on it finishes safely. Cost per entry: one atomic load.
- **Writers outlive reloads and change themselves.** The new router gets the same writer objects. Changing the file itself (a new path, reopening after rotation) is the writer's job. In `SlabWriter` only the I/O goroutine writes to the destination, so it can swap the destination between slabs and close the old one right away, with no lock and nothing on the hot path. That also gives reopen-on-SIGHUP, which logf lacks today.
- **A writer dropped by a reload** may still be in use by a `Handle` on the old router. Waiting exactly for those calls needs a counter touched on every entry, shared by all cores; closing it after a delay or at logger close avoids that.

Core changes this would need:

1. A swappable root `Handler` (small).
2. Destination swap inside `SlabWriter`, run by its I/O goroutine (small).
3. **Bag cache slots.** A `Bag` caches encoded fields for at most `maxCacheSlots` (2) encoders and never frees a slot (`StoreCache` is a no-op once full). Every new encoder gets a new slot, so after a reload or two the long-lived Bags made by `logger.With` at startup stop caching for the new encoders, and logging gets slower without any sign. Reusing an old slot number is wrong if the format changed. It needs eviction of slots whose encoder is retired, which again depends on knowing when the old router is no longer used. This also hits any program that creates more than two encoders over its life, reload or not.
4. A place to report a reload that failed, such as a file that would not open: the error sink for the synchronous path that logf does not have yet.
