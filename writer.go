package logf

import (
	"io"
	"os"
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
// the underlying type. Wrapping calls none of Write, Flush or Sync; for
// an *os.File it calls Stat once:
//   - Sync calls w.Sync() if available (e.g. *os.File). Sync is a no-op
//     for an *os.File that is a pipe, a socket or a character device
//     (a terminal, /dev/null): syncing those fails, with a different
//     error on each OS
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
	if w.syncer != nil {
		return w.syncer.Sync()
	}
	return nil
}

func asFlusher(w io.Writer) flusher {
	if f, ok := w.(flusher); ok {
		return f
	}
	return nil
}

func asSyncer(w io.Writer) syncer {
	s, ok := w.(syncer)
	if !ok {
		return nil
	}
	// File.Sync on a pipe, a socket or a terminal fails, with a different
	// error on each OS (EINVAL on Linux; ENOTTY or EBADF on macOS, where
	// EBADF also means a closed file). Decide by the file type instead.
	// If Stat fails, keep Sync so that its error is reported.
	if f, ok := w.(*os.File); ok {
		const unsyncable = os.ModeNamedPipe | os.ModeSocket | os.ModeCharDevice
		if fi, err := f.Stat(); err == nil && fi.Mode()&unsyncable != 0 {
			return nil
		}
	}
	return s
}
