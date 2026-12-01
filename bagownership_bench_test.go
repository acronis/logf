package logf

import "testing"

func BenchmarkLoggerWithSliceFields(b *testing.B) {
	logger, closeFn := benchLogger(LevelDebug, false)
	defer func() { _ = closeFn() }()
	id := []byte("abc-123")
	tags := []string{"a", "b"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = logger.With(ByteString("request_id", id), Strings("tags", tags))
	}
}

func BenchmarkLogPerCallSliceFields(b *testing.B) {
	logger, closeFn := benchLogger(LevelDebug, false)
	defer func() { _ = closeFn() }()
	id := []byte("abc-123")
	tags := []string{"a", "b"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		logger.Info(benchCtx, "request handled", ByteString("request_id", id), Strings("tags", tags))
	}
}
