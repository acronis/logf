package logf

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

func TestWriterSlotDropBeforeSet(t *testing.T) {
	slot := NewWriterSlot(WithSlotBuffer(0))
	n, err := slot.Write([]byte("dropped"))
	if err != nil {
		t.Fatal(err)
	}
	if n != 7 {
		t.Fatalf("got %d, want 7", n)
	}

	var buf bytes.Buffer
	mustSet(t, slot, &buf)

	_, _ = slot.Write([]byte("hello"))
	if buf.String() != "hello" {
		t.Fatalf("got %q, want %q", buf.String(), "hello")
	}
}

func TestWriterSlotBufferBeforeSet(t *testing.T) {
	slot := NewWriterSlot() // buffers by default
	_, _ = slot.Write([]byte("early1\n"))
	_, _ = slot.Write([]byte("early2\n"))

	var buf bytes.Buffer
	mustSet(t, slot, &buf)

	_, _ = slot.Write([]byte("late\n"))

	want := "early1\nearly2\nlate\n"
	if buf.String() != want {
		t.Fatalf("got %q, want %q", buf.String(), want)
	}
}

func TestWriterSlotBufferOverflow(t *testing.T) {
	var errOut bytes.Buffer
	slot := NewWriterSlot(WithSlotBuffer(10), WithSlotErrorWriter(&errOut))
	_, _ = slot.Write([]byte("12345"))    // 5 bytes, fits
	_, _ = slot.Write([]byte("67890"))    // 5 bytes, fits exactly
	_, _ = slot.Write([]byte("overflow")) // 8 bytes, doesn't fit — dropped entirely
	_, _ = slot.Write([]byte("x"))        // dropped too, the buffer is full

	var buf bytes.Buffer
	mustSet(t, slot, &buf)

	if want := "1234567890"; buf.String() != want {
		t.Fatalf("got %q, want %q", buf.String(), want)
	}
	if want := "logf: WriterSlot: 2 writes dropped before Set, the buffer was full\n"; errOut.String() != want {
		t.Fatalf("error writer got %q, want %q", errOut.String(), want)
	}
	if st := slot.Stats(); st.Dropped != 2 || st.Buffered != 0 {
		t.Fatalf("Stats after Set: got %+v, want Dropped 2, Buffered 0", st)
	}
}

func TestWriterSlotStatsBeforeSet(t *testing.T) {
	slot := NewWriterSlot(WithSlotBuffer(8))
	_, _ = slot.Write([]byte("12345"))
	_, _ = slot.Write([]byte("6789")) // does not fit

	if st := slot.Stats(); st.Buffered != 5 || st.Dropped != 1 {
		t.Fatalf("got %+v, want Buffered 5, Dropped 1", st)
	}
}

func TestWriterSlotNilErrorWriter(t *testing.T) {
	slot := NewWriterSlot(WithSlotBuffer(1), WithSlotErrorWriter(nil))
	_, _ = slot.Write([]byte("too long"))
	mustSet(t, slot, &bytes.Buffer{})
	if slot.Stats().Dropped != 1 {
		t.Fatal("the drop must still be counted")
	}
}

func TestWriterSlotNoDropReportWithoutDrops(t *testing.T) {
	var errOut bytes.Buffer
	slot := NewWriterSlot(WithSlotErrorWriter(&errOut))
	_, _ = slot.Write([]byte("early"))
	mustSet(t, slot, &bytes.Buffer{})

	if errOut.Len() != 0 {
		t.Fatalf("error writer got %q, want nothing", errOut.String())
	}
}

func TestWriterSlotSetWritesBufferBeforeReturning(t *testing.T) {
	slot := NewWriterSlot()
	_, _ = slot.Write([]byte("early"))

	w := &recordingWriter{}
	mustSet(t, slot, w)

	// No Write, Flush or Sync after Set: the buffer must already be out.
	if got := w.String(); got != "early" {
		t.Fatalf("got %q, want %q", got, "early")
	}
	if !w.flushed {
		t.Error("Set did not flush the destination after writing the buffer")
	}
}

func TestWriterSlotFailedSetChangesNothing(t *testing.T) {
	errBroken := errors.New("broken")
	for name, dst := range map[string]io.Writer{
		"write fails": &failWriter{err: errBroken},
		"flush fails": &flushFailWriter{err: errBroken},
	} {
		t.Run(name, func(t *testing.T) {
			slot := NewWriterSlot()
			_, _ = slot.Write([]byte("early"))

			if err := slot.Set(dst); !errors.Is(err, errBroken) {
				t.Fatalf("Set: got %v, want %v", err, errBroken)
			}
			if st := slot.Stats(); st.Buffered != 5 {
				t.Fatalf("buffer after failed Set: got %d bytes, want 5", st.Buffered)
			}

			// Still unset: writes keep buffering, and another writer can be set.
			_, _ = slot.Write([]byte(" late"))
			var buf bytes.Buffer
			mustSet(t, slot, &buf)
			if buf.String() != "early late" {
				t.Fatalf("got %q, want %q", buf.String(), "early late")
			}
		})
	}
}

func TestWriterSlotPanicInSetDoesNotLockTheSlot(t *testing.T) {
	slot := NewWriterSlot()
	_, _ = slot.Write([]byte("early"))

	func() {
		defer func() { _ = recover() }()
		_ = slot.Set(panicWriter{})
	}()

	done := make(chan struct{})
	var buf bytes.Buffer
	go func() {
		defer close(done)
		mustSet(t, slot, &buf)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Set after a recovered panic blocked: the slot stayed locked")
	}
	if buf.String() != "early" {
		t.Fatalf("got %q, want the buffer kept after the panic", buf.String())
	}
}

func TestWriterSlotSetShortWrite(t *testing.T) {
	slot := NewWriterSlot()
	_, _ = slot.Write([]byte("early"))

	if err := slot.Set(shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Set: got %v, want %v", err, io.ErrShortWrite)
	}
	if slot.Stats().Buffered != 5 {
		t.Fatal("a short write must keep the buffer")
	}
}

func TestWriterSlotSetTwice(t *testing.T) {
	slot := NewWriterSlot()

	var buf1, buf2 bytes.Buffer
	mustSet(t, slot, &buf1)
	if err := slot.Set(&buf2); err == nil {
		t.Fatal("second Set: got nil error")
	}
	_, _ = slot.Write([]byte("after"))

	if buf1.String() != "after" || buf2.Len() != 0 {
		t.Fatalf("buf1 %q, buf2 %q: want writes to stay on the first writer", buf1.String(), buf2.String())
	}
}

func TestWriterSlotSetNil(t *testing.T) {
	slot := NewWriterSlot()
	if err := slot.Set(nil); err == nil {
		t.Fatal("Set(nil): got nil error")
	}
	// The slot is still unset and usable.
	var buf bytes.Buffer
	mustSet(t, slot, &buf)
}

func TestWriterSlotDiscard(t *testing.T) {
	var errOut bytes.Buffer
	slot := NewWriterSlot(WithSlotBuffer(4), WithSlotErrorWriter(&errOut))
	_, _ = slot.Write([]byte("early"))
	_, _ = slot.Write([]byte("ok"))

	if err := slot.Discard(); err != nil {
		t.Fatal(err)
	}
	if slot.buf != nil {
		t.Error("Discard kept the buffer")
	}
	if n, err := slot.Write([]byte("late")); n != 4 || err != nil {
		t.Fatalf("Write after Discard: got (%d, %v), want (4, nil)", n, err)
	}
	if err := slot.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := slot.Sync(); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := slot.Set(&buf); err == nil {
		t.Fatal("Set after Discard: got nil error")
	}
	if err := slot.Discard(); err != nil {
		t.Fatalf("second Discard: %v", err)
	}
	if buf.Len() != 0 || errOut.Len() != 0 {
		t.Fatalf("got output %q and report %q, want neither", buf.String(), errOut.String())
	}
}

func TestWriterSlotDiscardAfterSet(t *testing.T) {
	slot := NewWriterSlot()
	var buf bytes.Buffer
	mustSet(t, slot, &buf)
	if err := slot.Discard(); err == nil {
		t.Fatal("Discard after Set: got nil error")
	}
	_, _ = slot.Write([]byte("still here"))
	if buf.String() != "still here" {
		t.Fatalf("got %q, want writes to keep going to the writer", buf.String())
	}
}

func TestWriterSlotFlushSync(t *testing.T) {
	slot := NewWriterSlot()

	// Before Set — no-op.
	if err := slot.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := slot.Sync(); err != nil {
		t.Fatal(err)
	}

	// After Set — delegates.
	w := &trackingWriter{}
	mustSet(t, slot, w)

	_ = slot.Flush()
	if !w.flushed {
		t.Error("Flush not delegated")
	}
	_ = slot.Sync()
	if !w.synced {
		t.Error("Sync not delegated")
	}
}

func TestWriterSlotWriteError(t *testing.T) {
	slot := NewWriterSlot()
	errBroken := errors.New("broken")
	mustSet(t, slot, &failWriter{err: errBroken})

	_, err := slot.Write([]byte("data"))
	if !errors.Is(err, errBroken) {
		t.Fatalf("got %v, want %v", err, errBroken)
	}
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestWriterSlotConcurrent(t *testing.T) {
	slot := NewWriterSlot(WithSlotBuffer(4096))
	var wg sync.WaitGroup

	// Writers before Set.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_, _ = slot.Write([]byte("x"))
			}
		}()
	}

	wg.Wait()

	buf := &safeBuffer{}
	mustSet(t, slot, buf)

	// Writers after Set.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_, _ = slot.Write([]byte("y"))
			}
		}()
	}
	wg.Wait()

	data := buf.String()
	yCount := 0
	for _, c := range data {
		if c == 'y' {
			yCount++
		}
	}
	if yCount != 1000 {
		t.Fatalf("got %d y's, want 1000", yCount)
	}
}

func TestWriterSlotSetKeepsOrder(t *testing.T) {
	// A write that arrives while Set is still writing the buffer must not
	// reach the destination before the buffer does.
	dst := &gatedBuffer{block: "early\n", started: make(chan struct{}), gate: make(chan struct{})}
	slot := NewWriterSlot()
	_, _ = slot.Write([]byte("early\n"))

	setDone := make(chan error)
	go func() { setDone <- slot.Set(dst) }()
	<-dst.started // Set is inside the destination's Write

	liveDone := make(chan struct{})
	go func() {
		_, _ = slot.Write([]byte("live\n"))
		close(liveDone)
	}()
	select {
	case <-liveDone:
		t.Fatal("a write finished while Set was still writing the buffer")
	case <-time.After(20 * time.Millisecond):
	}

	close(dst.gate)
	if err := <-setDone; err != nil {
		t.Fatal(err)
	}
	<-liveDone
	if got := dst.String(); got != "early\nlive\n" {
		t.Fatalf("got %q, want the buffer first", got)
	}
}

func TestWriterSlotConcurrentSetAndWrite(t *testing.T) {
	// Set is called while Write goroutines are active. With a buffer
	// large enough for everything, no write may be lost: each one is
	// either buffered and written by Set, or written after it.
	const writers, perWriter = 10, 1000
	for round := 0; round < 50; round++ {
		slot := NewWriterSlot()
		buf := &safeBuffer{}
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := 0; i < writers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for j := 0; j < perWriter; j++ {
					_, _ = slot.Write([]byte("w"))
				}
			}()
		}

		close(start)
		mustSet(t, slot, buf)
		wg.Wait()

		if got := len(buf.String()); got != writers*perWriter {
			t.Fatalf("round %d: got %d bytes, want %d", round, got, writers*perWriter)
		}
	}
}

// --- test helpers ---

func mustSet(t *testing.T, slot *WriterSlot, w io.Writer) {
	t.Helper()
	if err := slot.Set(w); err != nil {
		t.Fatalf("Set: %v", err)
	}
}

// gatedBuffer blocks a Write of exactly block until gate is closed, and
// closes started when that Write begins.
type gatedBuffer struct {
	block   string
	started chan struct{}
	gate    chan struct{}
	safeBuffer
}

func (b *gatedBuffer) Write(p []byte) (int, error) {
	if string(p) == b.block {
		close(b.started)
		<-b.gate
	}
	return b.safeBuffer.Write(p)
}

type flushFailWriter struct{ err error }

func (w *flushFailWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *flushFailWriter) Flush() error                { return w.err }
func (w *flushFailWriter) Sync() error                 { return nil }

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

type recordingWriter struct {
	bytes.Buffer
	flushed bool
}

func (w *recordingWriter) Flush() error { w.flushed = true; return nil }
func (w *recordingWriter) Sync() error  { return nil }

type trackingWriter struct {
	flushed bool
	synced  bool
}

func (w *trackingWriter) Write(p []byte) (int, error) { return len(p), nil }
func (w *trackingWriter) Flush() error                { w.flushed = true; return nil }
func (w *trackingWriter) Sync() error                 { w.synced = true; return nil }

type failWriter struct{ err error }

func (w *failWriter) Write([]byte) (int, error) { return 0, w.err }
func (w *failWriter) Flush() error              { return w.err }
func (w *failWriter) Sync() error               { return w.err }
