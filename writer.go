package logf

import (
	"io"
	"os"
	"syscall"
)

// Writer extends io.Writer with Flush and Sync — the two operations
// needed for reliable log delivery. Flush pushes buffered data to the
// underlying output, and Sync commits it to stable storage (think
// fsync). The Router calls Flush and Sync during its close sequence
// to make sure nothing is left in flight.
type Writer interface {
	io.Writer
	Flush() error
	Sync() error
}

// WriterFromIO upgrades a plain io.Writer to a Writer. If w already
// implements Writer, it is returned as-is — no wrapping overhead.
// Otherwise, the wrapper discovers Flush and Sync capabilities from
// the underlying type, without calling them:
//   - Sync calls w.Sync() if available (e.g. *os.File); EINVAL and
//     ENOTSUP from it, which mean the file (a pipe, a socket) cannot be
//     synced, are reported as success
//   - Flush calls w.Flush() if available (e.g. *bufio.Writer)
//   - Missing methods become no-ops
func WriterFromIO(w io.Writer) Writer {
	if sw, ok := w.(Writer); ok {
		return sw
	}
	return ioWriter{
		Writer:  w,
		flusher: asFlusher(w),
		syncer:  asSyncer(w),
	}
}

type flusher interface{ Flush() error }
type syncer interface{ Sync() error }

type ioWriter struct {
	io.Writer
	flusher flusher
	syncer  syncer
}

func (w ioWriter) Flush() error {
	if w.flusher != nil {
		return w.flusher.Flush()
	}
	return nil
}

func (w ioWriter) Sync() error {
	if w.syncer == nil {
		return nil
	}
	err := w.syncer.Sync()
	if syncUnsupported(err) {
		return nil
	}
	return err
}

// syncUnsupported reports whether err says only that the file cannot be
// synced: EINVAL or ENOTSUP, bare or as the sole cause of an
// *os.PathError. An error that carries anything else, such as one joined
// with EIO, is a real failure.
func syncUnsupported(err error) bool {
	if pathErr, ok := err.(*os.PathError); ok {
		err = pathErr.Err
	}
	return err == syscall.EINVAL || err == syscall.ENOTSUP
}

func asFlusher(w io.Writer) flusher {
	if f, ok := w.(flusher); ok {
		return f
	}
	return nil
}

func asSyncer(w io.Writer) syncer {
	if s, ok := w.(syncer); ok {
		return s
	}
	return nil
}
