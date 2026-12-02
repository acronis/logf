package logf

import (
	"errors"
	"sync"
	"testing"
)

type plainObject struct{}

func (plainObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldInt64("n", 1)
	return nil
}

func TestTextEncoderConcurrentNestedJSON(t *testing.T) {
	enc := Text().NoColor().DisableTime().DisableLevel().Build()
	want := "› o={\"n\":1} a=[1]\n"

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				buf, err := enc.Encode(Entry{Fields: []Field{Object("o", plainObject{}), Any("a", []interface{}{1})}})
				if err != nil {
					t.Error(err)
					return
				}
				if got := buf.String(); got != want {
					t.Errorf("got %q, want %q", got, want)
				}
				buf.Free()
			}
		}()
	}
	wg.Wait()
}

func TestDefaultErrorEncoderConcurrentFirstUse(t *testing.T) {
	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = NewErrorEncoder.Default()
			buf, err := enc.Encode(Entry{Fields: []Field{Error(errors.New("e"))}})
			if err == nil {
				buf.Free()
			}
		}()
	}
	wg.Wait()
}
