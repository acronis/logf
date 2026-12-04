package logf

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// panicsWithin runs fn in a goroutine and returns the recovered panic
// value. It fails the test if fn neither returns nor panics in time.
func panicsWithin(t *testing.T, fn func()) interface{} {
	t.Helper()
	done := make(chan interface{}, 1)
	go func() {
		defer func() { done <- recover() }()
		fn()
	}()
	select {
	case r := <-done:
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("call blocked")
		return nil
	}
}

func TestSlabWriterWriteAfterClosePanics(t *testing.T) {
	for _, drop := range []bool{false, true} {
		var out bytes.Buffer
		b := NewSlabWriter(&out).SlabSize(16).SlabCount(2)
		if drop {
			b.DropOnFull()
		}
		sw := b.Build()
		require.NoError(t, sw.Close())

		r := panicsWithin(t, func() {
			for i := 0; i < 10; i++ {
				_, _ = sw.Write([]byte("0123456789abcdef"))
			}
		})
		assert.Equal(t, "logf: SlabWriter.Write after Close", r, "dropOnFull=%v", drop)
	}
}

func TestSlabWriterFlushAfterClosePanics(t *testing.T) {
	var out bytes.Buffer
	sw := NewSlabWriter(&out).Build()
	require.NoError(t, sw.Close())

	assert.Equal(t, "logf: SlabWriter.Flush after Close", panicsWithin(t, func() { _ = sw.Flush() }))
	assert.NoError(t, sw.Close())
}

func TestRouterHandleAfterClosePanics(t *testing.T) {
	var out bytes.Buffer
	h, closeFn, err := NewRouter().Route(JSON().Build(), Output(LevelDebug, &out)).Build()
	require.NoError(t, err)
	require.NoError(t, closeFn())

	assert.Equal(t, "logf: Router.Handle after close",
		panicsWithin(t, func() { _ = h.Handle(context.Background(), Entry{Text: "x"}) }))
	assert.Empty(t, out.String())
}

func TestRouterCloseFlushesSharedSlabWriterBeforeClosingIt(t *testing.T) {
	var out bytes.Buffer
	sw := NewSlabWriter(&out).Build()
	h, closeFn, err := NewRouter().
		Route(JSON().DisableTime().Build(), OutputCloser(LevelDebug, sw)).
		Route(Text().NoColor().DisableTime().Build(), Output(LevelDebug, sw)).
		Build()
	require.NoError(t, err)
	require.NoError(t, h.Handle(context.Background(), Entry{Text: "m"}))

	assert.NoError(t, closeFn())
	assert.Equal(t, "{\"level\":\"error\",\"msg\":\"m\"}\n[ERR] m\n", out.String())
}
