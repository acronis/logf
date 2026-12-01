package logf

import (
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// encodeString encodes e and returns the output as a string.
func encodeString(t *testing.T, enc Encoder, e Entry) string {
	t.Helper()
	buf, err := enc.Encode(e)
	require.NoError(t, err)
	defer buf.Free()
	return buf.String()
}

func TestBagCacheConcurrentFirstEncode(t *testing.T) {
	encs := []Encoder{JSON().DisableTime().Build(), Text().NoColor().DisableTime().Build()}
	for _, enc := range encs {
		bag := NewBag(String("service", "a")).With(Int("n", 1))
		want := encodeString(t, enc, Entry{LoggerBag: NewBag(String("service", "a")).With(Int("n", 1))})

		start := make(chan struct{})
		got := make([]string, 16)
		var wg sync.WaitGroup
		for i := range got {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				buf, err := enc.Encode(Entry{LoggerBag: bag})
				if err != nil {
					return
				}
				got[i] = buf.String()
				buf.Free()
			}(i)
		}
		close(start)
		wg.Wait()

		for _, g := range got {
			assert.Equal(t, want, g)
		}
	}
}

func TestJSONEncoderBagCacheSeparator(t *testing.T) {
	t.Run("LoggerName", func(t *testing.T) {
		enc := JSON().DisableTime().DisableLevel().DisableMsg().DisableCaller().Build()
		bag := NewBag(String("service", "a"))

		for i := 0; i < 3; i++ {
			assert.Equal(t, `{"service":"a"}`+"\n", encodeString(t, enc, Entry{LoggerBag: bag}))
			assert.Equal(t, `{"logger":"app","service":"a"}`+"\n", encodeString(t, enc, Entry{LoggerBag: bag, LoggerName: "app"}))
		}
	})

	t.Run("ContextGroup", func(t *testing.T) {
		enc := JSON().DisableTime().Build()
		loggerBag := NewBag(Int("svc", 1))
		ctxBag := NewBag(Int("a", 1)).WithGroup("req")

		for i := 0; i < 3; i++ {
			first := encodeString(t, enc, Entry{Bag: ctxBag, LoggerBag: loggerBag, Text: "first", Fields: []Field{Int("x", 1)}})
			second := encodeString(t, enc, Entry{LoggerBag: loggerBag, Text: "second", Fields: []Field{Int("x", 2)}})

			assert.Equal(t, `{"level":"error","msg":"first","a":1,"req":{"svc":1,"x":1}}`+"\n", first)
			assert.Equal(t, `{"level":"error","msg":"second","svc":1,"x":2}`+"\n", second)
			assert.True(t, json.Valid([]byte(second)), second)
		}
	})

	t.Run("CachedParent", func(t *testing.T) {
		enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()
		parent := NewBag(Int("a", 1))
		_ = encodeString(t, enc, Entry{LoggerBag: parent})
		_ = encodeString(t, enc, Entry{LoggerBag: parent})

		child := parent.WithGroup("g").With(Int("b", 2))
		for i := 0; i < 3; i++ {
			assert.Equal(t, `{"logger":"n","a":1,"g":{"b":2,"c":3}}`+"\n",
				encodeString(t, enc, Entry{LoggerBag: child, LoggerName: "n", Fields: []Field{Int("c", 3)}}))
			assert.Equal(t, `{"a":1,"g":{"b":2,"c":3}}`+"\n",
				encodeString(t, enc, Entry{LoggerBag: child, Fields: []Field{Int("c", 3)}}))
		}
	})
}

func TestTextEncoderBagCache(t *testing.T) {
	t.Run("GroupOnCacheHit", func(t *testing.T) {
		enc := Text().NoColor().DisableTime().Build()
		bag := NewBag(Int("a", 1)).WithGroup("g").With(Int("b", 1))

		for i := 0; i < 3; i++ {
			assert.Equal(t, "[ERR] m › a=1 g.b=1 g.c=1\n",
				encodeString(t, enc, Entry{LoggerBag: bag, Text: "m", Fields: []Field{Int("c", 1)}}))
		}
	})

	t.Run("EmptyNode", func(t *testing.T) {
		enc := Text().NoColor().DisableTime().Build()
		empty := NewBag(Field{})
		emptyInGroup := NewBag().WithGroup("g").With(Field{})

		for i := 0; i < 3; i++ {
			assert.Equal(t, "[ERR] m\n", encodeString(t, enc, Entry{LoggerBag: empty, Text: "m"}))
			assert.Equal(t, "[ERR] m › c=1\n", encodeString(t, enc,
				Entry{LoggerBag: empty, Text: "m", Fields: []Field{Int("c", 1)}}))
			assert.Equal(t, "[ERR] m › g.c=1\n", encodeString(t, enc,
				Entry{LoggerBag: emptyInGroup, Text: "m", Fields: []Field{Int("c", 1)}}))
		}
	})

	t.Run("KeyWithLeadingSpace", func(t *testing.T) {
		enc := Text().NoColor().DisableTime().Build()
		afterEmpty := NewBag(String("ctx", ""))
		afterValue := NewBag(String("ctx", "x"))

		// The fragment is stored at its second encode; store it after an
		// empty value (no separator written) and after a non-empty one,
		// then replay it in both places.
		for _, storeAfter := range []*Bag{afterEmpty, afterValue} {
			keyBag := NewBag(String(" key", "value"))
			groupBag := NewBag().WithGroup(" g").With(String("k", "v"))
			for i := 0; i < 3; i++ {
				_ = encodeString(t, enc, Entry{Bag: storeAfter, LoggerBag: keyBag, Text: "m"})
				_ = encodeString(t, enc, Entry{Bag: storeAfter, LoggerBag: groupBag, Text: "m"})
			}
			assert.Equal(t, "[ERR] m › ctx= key=value\n", encodeString(t, enc,
				Entry{Bag: afterEmpty, LoggerBag: keyBag, Text: "m"}))
			assert.Equal(t, "[ERR] m › ctx=x  key=value\n", encodeString(t, enc,
				Entry{Bag: afterValue, LoggerBag: keyBag, Text: "m"}))
			assert.Equal(t, "[ERR] m ›  key=value\n", encodeString(t, enc,
				Entry{LoggerBag: keyBag, Text: "m"}))
			assert.Equal(t, "[ERR] m › ctx= g.k=v\n", encodeString(t, enc,
				Entry{Bag: afterEmpty, LoggerBag: groupBag, Text: "m"}))
			assert.Equal(t, "[ERR] m › ctx=x  g.k=v\n", encodeString(t, enc,
				Entry{Bag: afterValue, LoggerBag: groupBag, Text: "m"}))
		}
	})

	t.Run("ContextGroup", func(t *testing.T) {
		enc := Text().NoColor().DisableTime().Build()
		loggerBag := NewBag(Int("svc", 1))
		ctxGroup := NewBag(Int("a", 1)).WithGroup("req")
		ctxPlain := NewBag(Int("c", 1))

		for i := 0; i < 3; i++ {
			assert.Equal(t, "[ERR] first › a=1 req.svc=1 req.x=1\n", encodeString(t, enc,
				Entry{Bag: ctxGroup, LoggerBag: loggerBag, Text: "first", Fields: []Field{Int("x", 1)}}))
			assert.Equal(t, "[ERR] second › svc=1 x=2\n", encodeString(t, enc,
				Entry{LoggerBag: loggerBag, Text: "second", Fields: []Field{Int("x", 2)}}))
			assert.Equal(t, "[ERR] third › c=1 svc=1 x=3\n", encodeString(t, enc,
				Entry{Bag: ctxPlain, LoggerBag: loggerBag, Text: "third", Fields: []Field{Int("x", 3)}}))
		}
	})
}

func TestBagCacheAvailableToEveryEncoder(t *testing.T) {
	for i := 0; i < 3; i++ {
		_ = Text().Build()
		_ = JSON().Build()
	}

	enc := JSON().Build().(*jsonEncoder)
	bag := NewBag(String("service", "a"))
	_ = encodeString(t, enc, Entry{LoggerBag: bag})
	assert.Nil(t, bag.LoadCache(enc.slot), "cached on first encode")
	_ = encodeString(t, enc, Entry{LoggerBag: bag})

	assert.NotNil(t, bag.LoadCache(enc.slot), "encoder got no cache slot")
}

func TestBagCacheEntryLimit(t *testing.T) {
	bag := NewBag(String("service", "a"))
	for slot := 1; slot <= maxCacheSlots+1; slot++ {
		bag.StoreCache(slot, []byte{byte(slot)})
	}
	bag.StoreCache(1, []byte{42})

	for slot := 1; slot <= maxCacheSlots; slot++ {
		assert.Equal(t, []byte{byte(slot)}, bag.LoadCache(slot))
	}
	assert.Nil(t, bag.LoadCache(maxCacheSlots+1))
	assert.Nil(t, bag.LoadCache(0))
}

func TestBagCacheFullDoesNotAllocate(t *testing.T) {
	for _, build := range []func() Encoder{
		func() Encoder { return JSON().Build() },
		func() Encoder { return Text().NoColor().Build() },
	} {
		encs := []Encoder{build(), build(), build()}
		bag := NewBag(String("service", "api")).With(String("request_id", "abc-123"))
		for _, enc := range encs[:2] {
			for i := 0; i < 2; i++ {
				_ = encodeString(t, enc, Entry{LoggerBag: bag})
			}
		}
		require.Equal(t, maxCacheSlots, bag.cache.Load().n)

		// Encode with one encoder instance and one buffer, bypassing the
		// pools, so that only allocations made by the encoding itself count.
		third := encs[2]
		buf := GetBuffer()
		var encode func()
		switch e := third.(type) {
		case *jsonEncoder:
			c := e.pool.Get().(*jsonEncoder)
			encode = func() {
				buf.Data = buf.Data[:0]
				_ = c.encode(buf, Entry{LoggerBag: bag})
			}
		case *textEncoder:
			c := e.pool.Get().(*textEncoder)
			encode = func() {
				buf.Data = buf.Data[:0]
				c.groupPrefix = c.groupPrefix[:0]
				c.fieldSepDone = false
				_ = c.encode(buf, Entry{LoggerBag: bag})
			}
		}
		encode()
		assert.Zero(t, testing.AllocsPerRun(100, encode), "encoder beyond the per-Bag limit allocates")
		buf.Free()

		assert.Equal(t, encodeString(t, encs[0], Entry{LoggerBag: bag}), encodeString(t, third, Entry{LoggerBag: bag}))
	}
}
