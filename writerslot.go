package logf

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
)

// defaultSlotBufferSize is how many bytes a WriterSlot keeps before Set
// unless WithSlotBuffer says otherwise.
const defaultSlotBufferSize = 256 << 10

var errSlotSettled = errors.New("logf: WriterSlot already has a destination or was discarded")

// NewWriterSlot returns a new WriterSlot ready for use. Before Set is
// called, writes are buffered, up to 256 KB unless WithSlotBuffer sets
// another size.
func NewWriterSlot(opts ...WriterSlotOption) *WriterSlot {
	s := &WriterSlot{bufSize: defaultSlotBufferSize, errW: os.Stderr}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// WriterSlot is a placeholder Writer you can wire into a Logger now and
// connect to a real destination later via Set. This solves the
// chicken-and-egg problem where you need a Logger at startup but the
// actual output (file, network, etc.) is not ready yet.
//
// Before Set, writes are buffered in memory. Set writes the buffer to the
// destination before any later write, so entries keep their order. A
// write that does not fit in the buffer is dropped; Stats counts such
// writes and Set reports them to the error writer (os.Stderr by default).
// If no destination will ever come, call Discard to free the buffer.
// After Set, a write costs one atomic load on top of the destination's
// own Write; the slot takes no lock.
//
//	slot := logf.NewWriterSlot()
//	logger := logf.NewLogger().Output(slot).Build()
//	// ... later, when the destination is ready:
//	if err := slot.Set(file); err != nil {
//		// nothing changed: retry, try another writer, or Discard
//	}
//
// Write, Flush, Sync and Stats are safe for concurrent use. After Set
// they call the destination directly, so the destination must be safe
// for concurrent use too. The slot does not own the destination: it
// never closes it.
type WriterSlot struct {
	w         atomic.Pointer[writerRef]
	mu        sync.Mutex // protects everything below and setting w
	buf       []byte
	bufSize   int
	dropped   int64     // writes that did not fit in buf
	discarded bool      // Discard was called
	errW      io.Writer // where Set reports dropped writes
}

// WriterSlotStats is a snapshot of WriterSlot statistics.
type WriterSlotStats struct {
	Buffered int   // bytes waiting for Set
	Dropped  int64 // writes dropped before Set because the buffer was full
}

// writerRef wraps Writer to avoid double indirection through atomic.Pointer.
type writerRef struct{ w Writer }

// WriterSlotOption configures a WriterSlot at creation time.
type WriterSlotOption func(*WriterSlot)

// WithSlotBuffer sets how many bytes of early writes are kept before Set.
// Writes that do not fit entirely are dropped (no partial writes). Zero
// or a negative size disables buffering: writes before Set are dropped
// and not counted.
func WithSlotBuffer(size int) WriterSlotOption {
	return func(s *WriterSlot) {
		s.bufSize = max(size, 0)
	}
}

// WithSlotErrorWriter sets where Set reports writes dropped before it.
// Default is os.Stderr; pass io.Discard or nil to drop the report.
func WithSlotErrorWriter(w io.Writer) WriterSlotOption {
	return func(s *WriterSlot) {
		s.errW = w
	}
}

// Write writes p to the destination if Set has been called. Before Set,
// p is buffered, or dropped if it does not fit. After Discard, p is
// dropped.
func (s *WriterSlot) Write(p []byte) (int, error) {
	if ref := s.w.Load(); ref != nil {
		return ref.w.Write(p)
	}
	if s.bufSize == 0 {
		return len(p), nil
	}
	return s.writeBeforeSet(p)
}

// writeBeforeSet buffers p, unless Set finished while this call waited
// for the mutex: then p goes to the destination, after the buffer.
func (s *WriterSlot) writeBeforeSet(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ref := s.w.Load(); ref != nil {
		return ref.w.Write(p)
	}
	if len(p) <= s.bufSize-len(s.buf) {
		s.buf = append(s.buf, p...)
	} else {
		s.dropped++
	}
	return len(p), nil
}

// Flush delegates to the destination's Flush. No-op before Set.
func (s *WriterSlot) Flush() error {
	if ref := s.w.Load(); ref != nil {
		return ref.w.Flush()
	}
	return nil
}

// Sync delegates to the destination's Sync. No-op before Set.
func (s *WriterSlot) Sync() error {
	if ref := s.w.Load(); ref != nil {
		return ref.w.Sync()
	}
	return nil
}

// Set connects the slot to w. It writes the buffered data to w in one
// Write and flushes w, and only then routes later writes to w, so they
// cannot overtake the buffer. Writes that arrive while Set runs wait for
// it. The writer is wrapped via WriterFromIO if needed.
//
// If writing or flushing the buffer fails, Set returns the error and
// changes nothing: the buffer is kept and the slot stays unset, so the
// caller can retry, try another writer or call Discard. A retry may
// deliver part of the buffer twice.
//
// On success, if some writes were dropped because the buffer was full,
// Set reports how many to the error writer. Set returns an error if w is
// nil, or if Set has already succeeded or Discard was called.
func (s *WriterSlot) Set(w io.Writer) error {
	if w == nil {
		return errors.New("logf: WriterSlot.Set: nil writer")
	}
	dropped, err := s.install(WriterFromIO(w))
	if err != nil {
		return err
	}
	if dropped > 0 && s.errW != nil {
		reportDropped(s.errW, dropped)
	}
	return nil
}

// Discard tells the slot that no destination will be set. It frees the
// buffer, and every later write is dropped without being counted.
// Calling it again does nothing. Discard returns an error if Set has
// already succeeded.
func (s *WriterSlot) Discard() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.discarded {
		return nil
	}
	if s.w.Load() != nil {
		return errSlotSettled
	}
	s.buf = nil
	s.discarded = true
	s.w.Store(&writerRef{WriterFromIO(io.Discard)})
	return nil
}

// Stats returns a snapshot of the slot's statistics. The Dropped count
// keeps its value after Set and Discard.
func (s *WriterSlot) Stats() WriterSlotStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return WriterSlotStats{Buffered: len(s.buf), Dropped: s.dropped}
}

// install writes the buffer to dst and routes later writes to it, under
// the mutex. The deferred unlock keeps the slot usable if dst panics.
func (s *WriterSlot) install(dst Writer) (dropped int64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w.Load() != nil {
		return 0, errSlotSettled
	}
	if len(s.buf) > 0 {
		if err := writeBuffer(dst, s.buf); err != nil {
			return 0, err
		}
	}
	s.buf = nil
	s.w.Store(&writerRef{dst})
	return s.dropped, nil
}

// writeBuffer writes buf to w in one Write and flushes w.
func writeBuffer(w Writer, buf []byte) error {
	n, err := w.Write(buf)
	if err == nil && n < len(buf) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return err
	}
	return w.Flush()
}

// reportDropped tells w how many writes Set could not deliver. A panic in
// w is recovered: a broken error writer must not break Set.
func reportDropped(w io.Writer, dropped int64) {
	defer func() { _ = recover() }()
	fmt.Fprintf(w, "logf: WriterSlot: %d writes dropped before Set, the buffer was full\n", dropped)
}
