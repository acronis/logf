package logf

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestBagOwnsFieldSlice(t *testing.T) {
	fs := []Field{String("service", "a")}
	bag := NewBag(fs...)
	child := bag.With(fs...)
	fs[0] = String("service", "b")

	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()
	assert.Equal(t, `{"service":"a"}`+"\n", encodeOwned(t, enc, Entry{LoggerBag: bag}))
	assert.Equal(t, `{"service":"a","service":"a"}`+"\n", encodeOwned(t, enc, Entry{LoggerBag: child}))
}

func TestBagOwnsFieldData(t *testing.T) {
	b := []byte("abc")
	s := []string{"a"}
	i := []int64{1}
	n := []int{1}
	f := []float64{1}
	d := []time.Duration{time.Second}
	g := []byte("abc")

	bag := NewBag().With(
		ByteString("bs", b),
		Bytes("b", b),
		Strings("s", s),
		Ints64("i", i),
		Ints("n", n),
		Floats64("f", f),
		Durations("d", d),
		Group("g", ByteString("x", g)),
	)

	b[0], s[0], i[0], n[0], f[0], d[0], g[0] = 'X', "X", 2, 2, 2, time.Minute, 'X'

	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()
	assert.Equal(t,
		`{"bs":"abc","b":"YWJj","s":["a"],"i":[1],"n":[1],"f":[1],"d":["1s"],"g":{"x":"abc"}}`+"\n",
		encodeOwned(t, enc, Entry{LoggerBag: bag}))
}

func TestLoggerWithOwnsFieldData(t *testing.T) {
	var out bytes.Buffer
	logger := NewLogger().Output(&out).Build().WithCaller(false)

	buf := []byte("abc")
	l := logger.With(ByteString("s", buf))
	ctx := With(context.Background(), ByteString("c", buf))
	buf[0] = 'X'

	l.Info(ctx, "m")
	assert.Contains(t, out.String(), `"s":"abc"`)

	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()
	assert.Equal(t, `{"c":"abc"}`+"\n", encodeOwned(t, enc, Entry{Bag: BagFromContext(ctx)}))
}

func encodeOwned(t *testing.T, enc Encoder, e Entry) string {
	t.Helper()
	buf, err := enc.Encode(e)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Free()
	return buf.String()
}

func TestBagOwnsFieldsOfAnyCount(t *testing.T) {
	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()
	for n := 1; n <= 10; n++ {
		buf := []byte("abc")
		fs := make([]Field, n)
		want := "{"
		for i := range fs {
			fs[i] = ByteString("k", buf)
			if i > 0 {
				want += ","
			}
			want += `"k":"abc"`
		}
		bag := NewBag().With(fs...)
		buf[0] = 'X'
		fs[0] = Int("k", 0)

		assert.Equal(t, want+"}\n", encodeOwned(t, enc, Entry{LoggerBag: bag}), "n=%d", n)
		assert.Len(t, bag.OwnFields(), n)
	}
}
