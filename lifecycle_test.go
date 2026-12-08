package logf

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// returnsWithin runs fn in a goroutine and fails the test if it does not
// return in time.
func returnsWithin(t *testing.T, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("call blocked")
	}
}

func TestSlabWriterWriteAfterCloseFails(t *testing.T) {
	for _, drop := range []bool{false, true} {
		var out, errOut bytes.Buffer
		b := NewSlabWriter(&out).SlabSize(16).SlabCount(2).ErrorWriter(&errOut)
		if drop {
			b.DropOnFull()
		}
		sw := b.Build()
		require.NoError(t, sw.Close())

		var errs []error
		returnsWithin(t, func() {
			for i := 0; i < 10; i++ {
				_, err := sw.Write([]byte("0123456789abcdef"))
				errs = append(errs, err)
			}
		})
		for _, err := range errs {
			assert.ErrorIs(t, err, ErrClosed, "dropOnFull=%v", drop)
		}
		assert.Equal(t, "logf: SlabWriter: Write after Close, data is lost\n", errOut.String(),
			"dropOnFull=%v: reported once", drop)
		assert.Empty(t, out.String())
	}
}

func TestSlabWriterFlushAfterCloseFails(t *testing.T) {
	var out, errOut bytes.Buffer
	sw := NewSlabWriter(&out).ErrorWriter(&errOut).Build()
	require.NoError(t, sw.Close())

	assert.ErrorIs(t, sw.Flush(), ErrClosed)
	assert.ErrorIs(t, sw.Flush(), os.ErrClosed)
	assert.Equal(t, "logf: SlabWriter: Flush after Close, data is lost\n", errOut.String())
	assert.NoError(t, sw.Close())
}

func TestSlabWriterReportsToStderrByDefault(t *testing.T) {
	sw := NewSlabWriter(&bytes.Buffer{}).Build()
	defer sw.Close()
	assert.Equal(t, os.Stderr, sw.errW)
}

func TestSlabWriterErrorWriterNilDiscards(t *testing.T) {
	sw := NewSlabWriter(&bytes.Buffer{}).ErrorWriter(nil).Build()
	require.NoError(t, sw.Close())
	_, err := sw.Write([]byte("x"))
	assert.ErrorIs(t, err, ErrClosed)
}

// A SlabWriter given to OutputCloser in one route and to Output in a later
// one is flushed before it is closed, so closing the router does not use
// it after Close.
func TestRouterCloseFlushesSharedSlabWriterBeforeClosingIt(t *testing.T) {
	var out, errOut bytes.Buffer
	sw := NewSlabWriter(&out).ErrorWriter(&errOut).Build()
	h, closeFn, err := NewRouter().
		Route(JSON().DisableTime().Build(), OutputCloser(LevelDebug, sw)).
		Route(Text().NoColor().DisableTime().Build(), Output(LevelDebug, sw)).
		Build()
	require.NoError(t, err)
	require.NoError(t, h.Handle(context.Background(), Entry{Text: "m"}))

	assert.NoError(t, closeFn())
	assert.Equal(t, "{\"level\":\"error\",\"msg\":\"m\"}\n[ERR] m\n", out.String())
	assert.False(t, strings.Contains(errOut.String(), "after Close"), errOut.String())
}

// gatedWriter blocks every Write until release is closed and fails Sync.
type gatedWriter struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (w *gatedWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	<-w.release
	return len(p), nil
}

func (w *gatedWriter) Sync() error { return errors.New("sync failed") }

// A Close that arrives while another is draining waits for it and returns
// the same result, and so does every later Close.
func TestSlabWriterConcurrentCloseWaitsForFirst(t *testing.T) {
	w := &gatedWriter{started: make(chan struct{}), release: make(chan struct{})}
	sw := NewSlabWriter(w).ErrorWriter(io.Discard).Build()
	_, err := sw.Write([]byte("x"))
	require.NoError(t, err)

	first := make(chan error, 1)
	go func() { first <- sw.Close() }()
	<-w.started

	second := make(chan error, 1)
	go func() { second <- sw.Close() }()
	select {
	case err := <-second:
		t.Fatalf("second Close returned before the first drained: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(w.release)
	err1, err2 := <-first, <-second
	assert.EqualError(t, err1, "sync failed")
	assert.Equal(t, err1, err2)
	assert.Equal(t, err1, sw.Close())
}
