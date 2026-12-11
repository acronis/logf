package logf

import "testing"

type raceBenchArray []int64

func (a raceBenchArray) EncodeLogfArray(e TypeEncoder) error {
	for _, v := range a {
		e.EncodeTypeInt64(v)
	}
	return nil
}

func BenchmarkTextEncodeNestedParallel(b *testing.B) {
	enc := Text().NoColor().Build()
	fields := []Field{Object("user", plainObject{}), Array("ids", raceBenchArray{1, 2, 3})}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			buf, err := enc.Encode(Entry{Text: "request handled", Fields: fields})
			if err != nil {
				b.Error(err)
				return
			}
			buf.Free()
		}
	})
}
