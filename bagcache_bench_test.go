package logf

import "testing"

func benchmarkEncodeCachedBag(b *testing.B, enc Encoder, bag *Bag) {
	fields := []Field{Int("status", 200), String("path", "/api/v1/users")}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf, err := enc.Encode(Entry{LoggerBag: bag, Text: "request handled", Fields: fields})
		if err != nil {
			b.Fatal(err)
		}
		buf.Free()
	}
}

func BenchmarkJSONEncodeCachedBag(b *testing.B) {
	benchmarkEncodeCachedBag(b, JSON().Build(),
		NewBag(String("service", "api"), String("version", "1.2.3")).With(String("request_id", "abc-123")))
}

func BenchmarkJSONEncodeCachedGroupBag(b *testing.B) {
	benchmarkEncodeCachedBag(b, JSON().Build(),
		NewBag(String("service", "api")).WithGroup("http").With(String("method", "GET")))
}

func BenchmarkTextEncodeCachedBag(b *testing.B) {
	benchmarkEncodeCachedBag(b, Text().NoColor().Build(),
		NewBag(String("service", "api"), String("version", "1.2.3")).With(String("request_id", "abc-123")))
}

func BenchmarkTextEncodeCachedGroupBag(b *testing.B) {
	benchmarkEncodeCachedBag(b, Text().NoColor().Build(),
		NewBag(String("service", "api")).WithGroup("http").With(String("method", "GET")))
}

// benchmarkEncodeFullCache encodes a Bag whose cache is already taken by
// two other encoders.
func benchmarkEncodeFullCache(b *testing.B, build func() Encoder) {
	bag := NewBag(String("service", "api"), String("version", "1.2.3")).With(String("request_id", "abc-123"))
	for _, other := range []Encoder{build(), build()} {
		for i := 0; i < 2; i++ {
			buf, _ := other.Encode(Entry{LoggerBag: bag})
			buf.Free()
		}
	}
	benchmarkEncodeCachedBag(b, build(), bag)
}

func BenchmarkJSONEncodeFullCacheBag(b *testing.B) {
	benchmarkEncodeFullCache(b, func() Encoder { return JSON().Build() })
}

func BenchmarkTextEncodeFullCacheBag(b *testing.B) {
	benchmarkEncodeFullCache(b, func() Encoder { return Text().NoColor().Build() })
}
