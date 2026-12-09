package logf

import (
	"io"
	"testing"
)

// BenchmarkWriterSlotWrite measures Write after Set, the path every
// entry takes once the destination is connected.
func BenchmarkWriterSlotWrite(b *testing.B) {
	s := NewWriterSlot(WithSlotBuffer(4096))
	_, _ = s.Write([]byte("early\n"))
	if err := s.Set(io.Discard); err != nil {
		b.Fatal(err)
	}
	_, _ = s.Write([]byte("first\n"))
	p := []byte(`{"level":"info","msg":"request handled"}` + "\n")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = s.Write(p)
	}
}
