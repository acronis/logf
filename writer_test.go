package logf

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

	require.NoError(t, w.Sync())
	assert.Equal(t, 1, s.syncs)
}

func TestWriterFromIOReturnsSyncError(t *testing.T) {
	errSync := errors.New("sync failed")
	assert.ErrorIs(t, WriterFromIO(&syncRecorder{err: errSync}).Sync(), errSync)
}

func TestWriterFromIOSyncsRegularFile(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "log"))
	require.NoError(t, err)
	defer f.Close()

	w := WriterFromIO(f)
	require.NoError(t, w.Sync())

	// The syncer is kept: once the file is closed, Sync reports it.
	require.NoError(t, f.Close())
	assert.ErrorIs(t, w.Sync(), os.ErrClosed)
}

func TestWriterFromIOSyncsDirectory(t *testing.T) {
	// Only pipes, sockets and character devices are skipped; a directory
	// can be synced.
	d, err := os.Open(t.TempDir())
	require.NoError(t, err)
	w := WriterFromIO(d)

	// The syncer is kept: after the directory is closed, Sync reports it.
	require.NoError(t, d.Close())
	assert.ErrorIs(t, w.Sync(), os.ErrClosed)
}

func TestWriterFromIOSkipsSyncForPipe(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer r.Close()
	defer w.Close()

	// File.Sync on a pipe fails: EINVAL on Linux, EBADF on macOS.
	require.Error(t, w.Sync())
	assert.NoError(t, WriterFromIO(w).Sync())
}
