package logf

import (
	"bytes"
	"errors"
	"os"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWriterSlotFlushWritesPending(t *testing.T) {
	var out bytes.Buffer
	s := NewWriterSlot(WithSlotBuffer(100))
	_, _ = s.Write([]byte("early"))
	s.Set(&out)

	assert.NoError(t, s.Flush())
	assert.Equal(t, "early", out.String())

	_, _ = s.Write([]byte(" later"))
	assert.Equal(t, "early later", out.String())
}

func TestWriterSlotSyncWritesPending(t *testing.T) {
	var out bytes.Buffer
	s := NewWriterSlot(WithSlotBuffer(100))
	_, _ = s.Write([]byte("early"))
	s.Set(&out)

	assert.NoError(t, s.Sync())
	assert.Equal(t, "early", out.String())
}

// failFirstWriter fails its first Write and records the rest.
type failFirstWriter struct {
	calls int
	out   bytes.Buffer
}

func (w *failFirstWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		return 0, errors.New("disk full")
	}
	return w.out.Write(p)
}

func TestWriterSlotReportsPendingWriteError(t *testing.T) {
	t.Run("Write", func(t *testing.T) {
		w := &failFirstWriter{}
		s := NewWriterSlot(WithSlotBuffer(100))
		_, _ = s.Write([]byte("early"))
		s.Set(w)

		n, err := s.Write([]byte("later"))
		assert.EqualError(t, err, "disk full")
		assert.Equal(t, 5, n)
		assert.Equal(t, "later", w.out.String())
	})

	t.Run("Flush", func(t *testing.T) {
		w := &failFirstWriter{}
		s := NewWriterSlot(WithSlotBuffer(100))
		_, _ = s.Write([]byte("early"))
		s.Set(w)

		assert.EqualError(t, s.Flush(), "disk full")
		assert.NoError(t, s.Flush())
	})
}

type syncRecorder struct {
	syncs int
	err   error
}

func (s *syncRecorder) Write(p []byte) (int, error) { return len(p), nil }
func (s *syncRecorder) Sync() error                 { s.syncs++; return s.err }

func TestWriterFromIODoesNotSyncOnConstruction(t *testing.T) {
	s := &syncRecorder{}
	w := WriterFromIO(s)
	assert.Equal(t, 0, s.syncs)

	assert.NoError(t, w.Sync())
	assert.Equal(t, 1, s.syncs)
}

func TestWriterFromIOSyncUnsupported(t *testing.T) {
	for _, errno := range []syscall.Errno{syscall.EINVAL, syscall.ENOTSUP} {
		s := &syncRecorder{err: &os.PathError{Op: "sync", Path: "pipe", Err: errno}}
		assert.NoError(t, WriterFromIO(s).Sync())
	}

	for _, err := range []error{
		syscall.EINVAL,
		syscall.ENOTSUP,
	} {
		s := &syncRecorder{err: err}
		assert.NoError(t, WriterFromIO(s).Sync())
	}

	for _, err := range []error{
		&os.PathError{Op: "sync", Path: "file", Err: syscall.EIO},
		errors.Join(syscall.EINVAL, syscall.EIO),
		&os.PathError{Op: "sync", Path: "file", Err: errors.Join(syscall.ENOTSUP, syscall.EIO)},
	} {
		s := &syncRecorder{err: err}
		assert.ErrorIs(t, WriterFromIO(s).Sync(), syscall.EIO, "%v", err)
	}
}
