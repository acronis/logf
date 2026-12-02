package logf

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingObject struct{}

func (failingObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldInt64("n", 1)
	return errors.New("boom")
}

type failingArray struct{}

func (failingArray) EncodeLogfArray(e TypeEncoder) error {
	e.EncodeTypeInt64(1)
	return errors.New("boom")
}

type anyArray []interface{}

func (a anyArray) EncodeLogfArray(e TypeEncoder) error {
	for _, v := range a {
		e.EncodeTypeAny(v)
	}
	return nil
}

func encodeFields(t *testing.T, enc Encoder, fs ...Field) string {
	t.Helper()
	buf, err := enc.Encode(Entry{Fields: fs})
	require.NoError(t, err)
	defer buf.Free()
	return buf.String()
}

func TestJSONEncoderEncodeErrors(t *testing.T) {
	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()

	cases := []struct {
		name   string
		fields []Field
		golden string
	}{
		{"AnyUnsupported", []Field{Any("ch", make(chan int)), Int("n", 1)},
			`{"chError":"json: unsupported type: chan int","n":1}`},
		{"AnyUnsupportedLast", []Field{Int("n", 1), Any("ch", make(chan int))},
			`{"n":1,"chError":"json: unsupported type: chan int"}`},
		{"AnyUnsupportedInGroup", []Field{Group("g", Any("ch", make(chan int)), Int("n", 1))},
			`{"g":{"chError":"json: unsupported type: chan int","n":1}}`},
		{"AnyInArray", []Field{Array("a", anyArray{map[string]int{"x": 1}, "y", make(chan int)})},
			`{"a":[{"x":1},"y","<logf: json: unsupported type: chan int>"]}`},
		{"Object", []Field{Object("o", failingObject{}), Int("n", 2)},
			`{"o":{"n":1},"oError":"boom","n":2}`},
		{"InlineObject", []Field{Inline(failingObject{})},
			`{"n":1,"Error":"boom"}`},
		{"Array", []Field{Array("a", failingArray{})},
			`{"a":[1],"aError":"boom"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := encodeFields(t, enc, tc.fields...)
			assert.Equal(t, tc.golden+"\n", got)
			assert.True(t, json.Valid([]byte(got)), got)
		})
	}
}

func TestTextEncoderEncodeErrors(t *testing.T) {
	enc := Text().NoColor().DisableTime().DisableLevel().Build()

	assert.Equal(t, "› chError=\"json: unsupported type: chan int\" n=1\n",
		encodeFields(t, enc, Any("ch", make(chan int)), Int("n", 1)))
	assert.Equal(t, "› n=1 chError=\"json: unsupported type: chan int\"\n",
		encodeFields(t, enc, Int("n", 1), Any("ch", make(chan int))))
	assert.Equal(t, "› g.chError=\"json: unsupported type: chan int\" g.n=1\n",
		encodeFields(t, enc, Group("g", Any("ch", make(chan int)), Int("n", 1))))
	assert.Equal(t, "› o={\"n\":1} oError=boom\n",
		encodeFields(t, enc, Object("o", failingObject{})))
	assert.Equal(t, "› a=[1] aError=boom\n",
		encodeFields(t, enc, Array("a", failingArray{})))
	assert.Equal(t, "› n=1 Error=boom\n",
		encodeFields(t, enc, Inline(failingObject{})))
	assert.Equal(t, "› a=[{\"x\":1},\"y\",\"<logf: json: unsupported type: chan int>\"]\n",
		encodeFields(t, enc, Array("a", anyArray{map[string]int{"x": 1}, "y", make(chan int)})))
}

// An unsupported value in a logger Bag goes through the Bag cache; the
// cached fragment must hold the error field and no dangling key.
func TestEncodeErrorsAnyInBag(t *testing.T) {
	bag := NewBag(Any("ch", make(chan int)), Int("svc", 1))
	for _, tc := range []struct {
		enc  Encoder
		want string
	}{
		{JSON().DisableTime().DisableLevel().DisableMsg().Build(), `{"chError":"json: unsupported type: chan int","svc":1,"n":2}` + "\n"},
		{Text().NoColor().DisableTime().DisableLevel().Build(), "› chError=\"json: unsupported type: chan int\" svc=1 n=2\n"},
	} {
		for i := 0; i < 3; i++ {
			buf, err := tc.enc.Encode(Entry{LoggerBag: bag, Fields: []Field{Int("n", 2)}})
			require.NoError(t, err)
			assert.Equal(t, tc.want, buf.String(), "encode %d", i)
			buf.Free()
		}
	}
}
