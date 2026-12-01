package logf

import (
	"io"
	"testing"
)

func BenchmarkWriterSlotWrite(b *testing.B) {
	s := NewWriterSlot(WithSlotBuffer(4096))
	_, _ = s.Write([]byte("early\n"))
	s.Set(io.Discard)
	_, _ = s.Write([]byte("first\n"))
	p := []byte(`{"level":"info","msg":"request handled"}` + "\n")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.Write(p)
	}
}
