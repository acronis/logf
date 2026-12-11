package logf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// The tests in this file share one encoder, logger or slog.Logger between
// goroutines that start together and encode the same entries, so that
// `go test -race` catches state an encoder shares between the clones it
// encodes with. Every field kind is written three ways: as a per-call
// field, from a Logger Bag and from a context Bag, with groups. Each Bag
// is encoded many times by the same encoder, which takes it through the
// cache paths: first encode, store, hit. The same Bags are also encoded
// by more encoders than a Bag has cache slots, so cache entries for
// several slots are published concurrently and the encoders left without
// a slot fall back to encoding.

const (
	raceGoroutines = 8
	raceRounds     = 4
)

// raceEncoder builds a fresh encoder of one kind. jsonOutput tells that
// every encoded entry is a JSON document.
type raceEncoder struct {
	name       string
	build      func() Encoder
	jsonOutput bool
}

var raceEncoders = []raceEncoder{
	{name: "JSON", build: func() Encoder { return JSON().Build() }, jsonOutput: true},
	{
		name: "JSONCustomError",
		build: func() Encoder {
			return JSON().EncodeError(NewErrorEncoder(ErrorEncoderConfig{VerboseFieldSuffix: "_v"})).Build()
		},
		jsonOutput: true,
	},
	{name: "Text", build: func() Encoder { return Text().Build() }},
	{name: "TextNoColor", build: func() Encoder { return Text().NoColor().Build() }},
}

// raceField builds a field of one kind. It is called again for every use,
// so that Bags built from it in different places share nothing.
type raceField struct {
	name string
	mk   func() Field
}

var raceTime = time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)

var raceFields = []raceField{
	{"Bool", func() Field { return Bool("bool", true) }},
	{"Int", func() Field { return Int("int", -1) }},
	{"Int64", func() Field { return Int64("int64", -64) }},
	{"Int32", func() Field { return Int32("int32", -32) }},
	{"Int16", func() Field { return Int16("int16", -16) }},
	{"Int8", func() Field { return Int8("int8", -8) }},
	{"Uint", func() Field { return Uint("uint", 1) }},
	{"Uint64", func() Field { return Uint64("uint64", 64) }},
	{"Uint32", func() Field { return Uint32("uint32", 32) }},
	{"Uint16", func() Field { return Uint16("uint16", 16) }},
	{"Uint8", func() Field { return Uint8("uint8", 8) }},
	{"Float64", func() Field { return Float64("float64", 6.4) }},
	{"Float32", func() Field { return Float32("float32", 3.2) }},
	{"Duration", func() Field { return Duration("duration", 1500*time.Millisecond) }},
	{"Bytes", func() Field { return Bytes("bytes", []byte("raw bytes")) }},
	{"String", func() Field { return String("string", `quoted "value" with spaces`) }},
	{"ByteString", func() Field { return ByteString("bytestring", []byte("byte string")) }},
	{"Strings", func() Field { return Strings("strings", []string{"a", "b c"}) }},
	{"Ints", func() Field { return Ints("ints", []int{1, 2}) }},
	{"Ints64", func() Field { return Ints64("ints64", []int64{3, 4}) }},
	{"Floats64", func() Field { return Floats64("floats64", []float64{0.5, 1.5}) }},
	{"Durations", func() Field { return Durations("durations", []time.Duration{time.Second, time.Minute}) }},
	{"Time", func() Field { return Time("time", raceTime) }},
	{"TimeZero", func() Field { return Time("time0", time.Time{}) }},
	{"Error", func() Field { return Error(errors.New("plain error")) }},
	{"ErrorVerbose", func() Field { return Error(&verboseError{"short", "full text"}) }},
	{"ErrorNil", func() Field { return Error(nil) }},
	{"NamedError", func() Field { return NamedError("cause", fmt.Errorf("wrapped: %w", errors.New("inner"))) }},
	{"Array", func() Field { return Array("array", raceArray{depth: 1}) }},
	{"ArrayFailing", func() Field { return Array("array_failing", failingArray{}) }},
	{"Object", func() Field { return Object("object", raceObject{depth: 1}) }},
	{"ObjectFailing", func() Field { return Object("object_failing", failingObject{}) }},
	{"Inline", func() Field { return Inline(raceObject{}) }},
	{"Group", func() Field {
		return Group("group", Int("x", 1), Group("inner", String("y", "z"), Object("o", raceObject{})))
	}},
	{"GroupEmptyKey", func() Field { return Group("", Int("flat", 1)) }},
	{"Stringer", func() Field { return Stringer("stringer", raceStringer{}) }},
	{"StringerNil", func() Field { return Stringer("stringer_nil", nil) }},
	{"Formatter", func() Field { return Formatter("formatter", "%05.1f", 3.14159) }},
	{"FormatterV", func() Field { return FormatterV("formatterv", raceStruct{Name: "n", N: 1}) }},
	{"AnyMap", func() Field { return Any("any_map", map[string]interface{}{"k": 1, "l": []int{2}}) }},
	{"AnyStruct", func() Field { return Any("any_struct", raceStruct{Name: "s", N: 2}) }},
	{"AnyStructPtr", func() Field { return Any("any_ptr", &raceStruct{Name: "p", N: 3}) }},
	{"AnyError", func() Field { return Any("any_error", errors.New("any error")) }},
	{"AnySlice", func() Field { return Any("any_slice", []interface{}{1, "two", nil}) }},
	{"AnyObject", func() Field { return Any("any_object", raceObject{}) }},
	{"AnyArray", func() Field { return Any("any_array", raceArray{}) }},
	{"AnyNil", func() Field { return Any("any_nil", nil) }},
	{"AnyUnmarshalable", func() Field { return Any("any_bad", func() {}) }},
	{"Optional", func() Field { return String("optional", "").Optional() }},
}

func TestRaceEncoders(t *testing.T) {
	for _, re := range raceEncoders {
		t.Run(re.name, func(t *testing.T) {
			for _, rf := range raceFields {
				t.Run(rf.name, func(t *testing.T) {
					t.Run("Encode", func(t *testing.T) {
						raceEncode(t, re, rf.mk, func(enc Encoder) Encoder { return enc })
					})
					t.Run("Clone", func(t *testing.T) {
						raceEncode(t, re, rf.mk, func(enc Encoder) Encoder { return enc.Clone() })
					})
					t.Run("CloneDirect", func(t *testing.T) {
						raceCloneDirect(t, re, rf.mk)
					})
					t.Run("Logger", func(t *testing.T) {
						raceLogger(t, re, rf.mk)
					})
				})
			}
			t.Run("AllFields", func(t *testing.T) {
				raceEncode(t, re, allRaceFields, func(enc Encoder) Encoder { return enc })
				raceLogger(t, re, allRaceFields)
			})
			t.Run("Slog", func(t *testing.T) {
				raceSlog(t, re)
			})
		})
	}
}

func TestRaceSharedBags(t *testing.T) {
	if len(raceEncoders) <= maxCacheSlots {
		t.Fatalf("%d encoders do not overflow %d cache slots", len(raceEncoders), maxCacheSlots)
	}
	for _, rf := range raceFields {
		t.Run(rf.name, func(t *testing.T) {
			raceSharedBags(t, rf.mk)
		})
	}
}

// raceEncode encodes raceEntries through one shared encoder from all
// goroutines. Each goroutine encodes with use(shared), called once per
// entry, and compares the output with what a separate encoder of the same
// kind gives for an equal entry encoded on its own.
func raceEncode(t *testing.T, re raceEncoder, mk func() Field, use func(Encoder) Encoder) {
	want := raceWant(t, re, mk)
	shared := re.build()
	entries := raceEntries(mk)
	raceRun(func(int) {
		for r := 0; r < raceRounds; r++ {
			for i, e := range entries {
				buf, err := use(shared).Encode(e)
				if err != nil {
					t.Error(err)
					return
				}
				if got := buf.String(); got != want[i] {
					t.Errorf("entry %d:\ngot  %q\nwant %q", i, got, want[i])
				}
				buf.Free()
			}
		}
	})
}

// raceSharedBags encodes the same raceEntries through one encoder of every
// kind in raceEncoders from all goroutines, each goroutine starting with a
// different encoder. Output is compared per encoder kind as in raceEncode.
func raceSharedBags(t *testing.T, mk func() Field) {
	want := make([][]string, len(raceEncoders))
	shared := make([]Encoder, len(raceEncoders))
	for k, re := range raceEncoders {
		want[k] = raceWant(t, re, mk)
		shared[k] = re.build()
	}
	entries := raceEntries(mk)
	raceRun(func(g int) {
		for r := 0; r < raceRounds; r++ {
			for j := range shared {
				k := (g + j) % len(shared)
				for i, e := range entries {
					buf, err := shared[k].Encode(e)
					if err != nil {
						t.Error(err)
						return
					}
					if got := buf.String(); got != want[k][i] {
						t.Errorf("%s, entry %d:\ngot  %q\nwant %q", raceEncoders[k].name, i, got, want[k][i])
					}
					buf.Free()
				}
			}
		}
	})
}

// raceCloneDirect writes through clones of one shared encoder, each used
// by one goroutine as a TypeEncoderFactory and FieldEncoder on a private
// buffer, the way an encoder uses its clones. Encode would take a clone
// from the shared pool instead, so only this path reaches state a clone
// was given by Clone. Output is compared with a clone of a separate
// encoder of the same kind.
func raceCloneDirect(t *testing.T, re raceEncoder, mk func() Field) {
	want := raceWriteClone(re.build().Clone(), mk)
	shared := re.build()
	raceRun(func(int) {
		for r := 0; r < raceRounds; r++ {
			if got := raceWriteClone(shared.Clone(), mk); got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		}
	})
}

// raceWant returns what a fresh encoder of kind re gives for each entry of
// raceEntries(mk), with Bags no other encoder has seen.
func raceWant(t *testing.T, re raceEncoder, mk func() Field) []string {
	ref := re.build()
	var want []string
	for _, e := range raceEntries(mk) {
		buf, err := ref.Encode(e)
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, buf.String())
		buf.Free()
	}
	return want
}

// raceEntries returns entries carrying the field mk builds per call, from
// a Logger Bag, from a context Bag, from both, and from Bags that end in
// groups with no fields, with and without per-call fields. Logger Bags
// share a parent node.
func raceEntries(mk func() Field) []Entry {
	root := NewBag(String("service", "api"), mk())
	loggerBag := root.With(mk()).WithGroup("lg").With(mk()).WithGroup("lg2").With(mk(), Int("n", 1))
	ctxBag := NewBag(mk()).WithGroup("cg").With(mk())
	base := Entry{Level: LevelInfo, Time: raceTime, LoggerName: "svc.sub", Text: "message"}

	var entries []Entry
	add := func(lb, cb *Bag, fs ...Field) {
		e := base
		e.LoggerBag, e.Bag, e.Fields = lb, cb, fs
		entries = append(entries, e)
	}
	add(nil, nil, mk(), Group("g", mk(), Group("gg", mk())))
	add(loggerBag, nil, mk())
	add(root, nil)
	add(nil, ctxBag, mk())
	add(loggerBag, ctxBag, mk(), Group("g", mk()))
	add(root.WithGroup("empty"), NewBag(mk()).WithGroup("e1").WithGroup("e2"), mk())
	add(root.WithGroup("empty"), NewBag(mk()).WithGroup("e1").WithGroup("e2"))
	add(NewBag().WithGroup("empty"), NewBag(mk()).WithGroup("e1").WithGroup("e2"))
	return entries
}

// raceLogger logs through one shared Logger, derived Loggers and a shared
// context Bag from all goroutines. Output goes to a writer that checks
// every write is one whole entry.
func raceLogger(t *testing.T, re raceEncoder, mk func() Field) {
	w := &raceLineChecker{t: t, jsonOutput: re.jsonOutput}
	base := New(NewContextHandler(NewSyncHandler(LevelDebug, w, re.build())))
	named := base.WithName("svc").With(mk())
	grouped := named.WithGroup("lg").With(mk()).WithGroup("lg2").With(mk())

	ctx := With(context.Background(), mk())
	ctx = ContextWithBag(ctx, BagFromContext(ctx).WithGroup("cg"))
	ctx = With(ctx, mk())
	bg := context.Background()

	raceRun(func(int) {
		for r := 0; r < raceRounds; r++ {
			base.Info(bg, "plain", mk())
			named.Warn(ctx, "named", mk(), Group("g", mk()))
			grouped.Error(ctx, "grouped", mk())
			grouped.Debugx("no context", mk())
			grouped.With(mk()).Info(ctx, "per-call With", mk())
		}
	})
}

// raceSlog logs through one shared slog.Logger made by Logger.Slog, with
// attributes and groups added on the slog side, from all goroutines.
func raceSlog(t *testing.T, re raceEncoder) {
	w := &raceLineChecker{t: t, jsonOutput: re.jsonOutput}
	logger := New(NewContextHandler(NewSyncHandler(LevelDebug, w, re.build()))).
		With(String("service", "api")).WithGroup("lg").With(Object("o", raceObject{}))
	sl := logger.Slog().
		With("a", 1, slog.Group("sg", "b", 2)).
		WithGroup("sg2").
		With("err", errors.New("slog error"), "obj", raceObject{depth: 1})
	ctx := With(context.Background(), String("trace", "t1"), Any("m", map[string]int{"k": 1}))

	raceRun(func(int) {
		for r := 0; r < raceRounds; r++ {
			sl.InfoContext(ctx, "slog",
				slog.Bool("bool", true),
				slog.Int("int", -1),
				slog.Uint64("uint64", 1),
				slog.Float64("float64", 0.5),
				slog.String("string", "s v"),
				slog.Time("time", raceTime),
				slog.Duration("duration", time.Second),
				slog.Group("grp", slog.Int("x", 1), slog.Any("arr", raceArray{depth: 1})),
				slog.Any("map", map[string]int{"k": 1}),
				slog.Any("struct", &raceStruct{Name: "p", N: 3}),
				slog.Any("error", &verboseError{"short", "full text"}),
				slog.Any("stringer", raceStringer{}),
			)
			sl.Warn("no context", "k", "v")
		}
	})
}

// raceLineChecker is an io.Writer that checks each write is one whole
// entry: a single line, and a JSON document for JSON encoders. It keeps
// no state between writes, so it adds no synchronization between the
// goroutines that log.
type raceLineChecker struct {
	t          *testing.T
	jsonOutput bool
}

func (w *raceLineChecker) Write(p []byte) (int, error) {
	if len(p) == 0 || bytes.IndexByte(p, '\n') != len(p)-1 {
		w.t.Errorf("write is not one line: %q", p)
	}
	if w.jsonOutput && !json.Valid(p) {
		w.t.Errorf("write is not valid JSON: %q", p)
	}
	return len(p), nil
}

// raceObject writes a field of every FieldEncoder kind. With depth above
// zero it also nests a raceObject and a raceArray of depth one less.
type raceObject struct{ depth int }

func (o raceObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldAny("any", map[string]int{"a": 1})
	e.EncodeFieldBool("bool", true)
	e.EncodeFieldInt64("int64", -1)
	e.EncodeFieldUint64("uint64", 1)
	e.EncodeFieldFloat64("float64", 0.25)
	e.EncodeFieldDuration("duration", time.Second)
	e.EncodeFieldError("error", &verboseError{"short", "full text"})
	e.EncodeFieldTime("time", raceTime)
	e.EncodeFieldString("string", "s v")
	e.EncodeFieldStrings("strings", []string{"a", "b"})
	e.EncodeFieldBytes("bytes", []byte("b"))
	e.EncodeFieldInts64("ints64", []int64{1, 2})
	e.EncodeFieldFloats64("floats64", []float64{0.5})
	e.EncodeFieldDurations("durations", []time.Duration{time.Millisecond})
	e.EncodeFieldGroup("group", []Field{Int("x", 1), Any("y", raceStruct{Name: "g"})})
	if o.depth > 0 {
		e.EncodeFieldArray("array", raceArray{depth: o.depth - 1})
		e.EncodeFieldObject("object", raceObject{depth: o.depth - 1})
	}
	return nil
}

// raceArray writes an element of every TypeEncoder kind. With depth above
// zero it also nests a raceObject and a raceArray of depth one less.
type raceArray struct{ depth int }

func (a raceArray) EncodeLogfArray(e TypeEncoder) error {
	e.EncodeTypeAny(map[string]int{"a": 1})
	e.EncodeTypeBool(true)
	e.EncodeTypeInt64(-1)
	e.EncodeTypeUint64(1)
	e.EncodeTypeFloat64(0.25)
	e.EncodeTypeDuration(time.Second)
	e.EncodeTypeTime(raceTime)
	e.EncodeTypeString("s v")
	e.EncodeTypeStrings([]string{"a", "b"})
	e.EncodeTypeBytes([]byte("b"))
	e.EncodeTypeInts64([]int64{1, 2})
	e.EncodeTypeFloats64([]float64{0.5})
	e.EncodeTypeDurations([]time.Duration{time.Millisecond})
	unsafeBytes := []byte("unsafe bytes")
	e.EncodeTypeUnsafeBytes(unsafe.Pointer(&unsafeBytes))
	if a.depth > 0 {
		e.EncodeTypeArray(raceArray{depth: a.depth - 1})
		e.EncodeTypeObject(raceObject{depth: a.depth - 1})
	}
	return nil
}

type raceStruct struct {
	Name string
	N    int
}

type raceStringer struct{}

func (raceStringer) String() string { return "stringer value" }

// raceWriteClone writes a field built by mk, an object, an array and an
// Any value through enc, a clone, into a new buffer and returns the text.
func raceWriteClone(enc Encoder, mk func() Field) string {
	buf := GetBuffer()
	defer buf.Free()
	te := enc.(TypeEncoderFactory).TypeEncoder(buf)
	mk().Accept(te.(FieldEncoder))
	te.EncodeTypeObject(raceObject{depth: 1})
	te.EncodeTypeArray(raceArray{depth: 1})
	te.EncodeTypeAny(map[string]int{"k": 1})
	return buf.String()
}

// allRaceFields returns a Group with a field of every kind in raceFields.
func allRaceFields() Field {
	fs := make([]Field, 0, len(raceFields))
	for _, rf := range raceFields {
		fs = append(fs, rf.mk())
	}
	return Group("all", fs...)
}

// raceRun runs fn on raceGoroutines goroutines released together, passing
// each its index, and waits for all of them.
func raceRun(fn func(g int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < raceGoroutines; i++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			<-start
			fn(g)
		}(i)
	}
	close(start)
	wg.Wait()
}
