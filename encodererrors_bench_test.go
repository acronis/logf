package logf

import (
	"errors"
	"testing"
)

type benchObject struct{}

func (benchObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldInt64("id", 42)
	e.EncodeFieldString("name", "alice")
	return nil
}

type benchArray []int64

func (a benchArray) EncodeLogfArray(e TypeEncoder) error {
	for _, v := range a {
		e.EncodeTypeInt64(v)
	}
	return nil
}

type benchAnyValue struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

var errBench = errors.New("connection refused")

func benchmarkEncodeNested(b *testing.B, enc Encoder) {
	fields := []Field{
		Object("user", benchObject{}),
		Array("ids", benchArray{1, 2, 3}),
		Any("value", benchAnyValue{ID: 1, Name: "x"}),
		Error(errBench),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf, err := enc.Encode(Entry{Text: "request handled", Fields: fields})
		if err != nil {
			b.Fatal(err)
		}
		buf.Free()
	}
}

func BenchmarkJSONEncodeNested(b *testing.B) {
	benchmarkEncodeNested(b, JSON().Build())
}

func BenchmarkTextEncodeNested(b *testing.B) {
	benchmarkEncodeNested(b, Text().NoColor().Build())
}
