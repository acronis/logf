package logf

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextEncoder(t *testing.T) {
	testCases := []encoderTestCase{
		{
			"Message",
			Entry{Text: "m"},
			"[ERR] m\n",
		},
		{
			"LevelDebug",
			Entry{Level: LevelDebug},
			"[DBG]\n",
		},
		{
			"LevelInfo",
			Entry{Level: LevelInfo},
			"[INF]\n",
		},
		{
			"LevelWarn",
			Entry{Level: LevelWarn},
			"[WRN]\n",
		},
		{
			"LevelError",
			Entry{Level: LevelError},
			"[ERR]\n",
		},
		{
			"LoggerName",
			Entry{LoggerName: "logger.name"},
			"[ERR] logger.name:\n",
		},
		{
			"CallerPC",
			Entry{CallerPC: CallerPC(0)},
			"", // checked separately below
		},
		{
			"FieldsNumbers",
			Entry{
				Fields: []Field{
					Bool("bool", true),
					Int("int", 42), Int64("int64", 42), Int32("int32", 42), Int16("int16", 42), Int8("int8", 42),
					Uint("uint", 42), Uint64("uint64", 42), Uint32("uint32", 42), Uint16("uint16", 42), Uint8("uint8", 42),
					Float64("float64", 4.2), Float32("float32", 4.2),
				},
			},
			"[ERR] › bool=true int=42 int64=42 int32=42 int16=42 int8=42 uint=42 uint64=42 uint32=42 uint16=42 uint8=42 float64=4.2 float32=4.199999809265137\n",
		},
		{
			"FieldsSlices",
			Entry{
				Fields: []Field{
					Ints("ints", []int{42}), Ints64("ints64", []int64{42}),
					Floats64("floats64", []float64{4.2}),
				},
			},
			"[ERR] › ints=[42] ints64=[42] floats64=[4.2]\n",
		},
		{
			"FieldsDuration",
			Entry{
				Fields: []Field{
					Duration("duration", time.Second),
					Durations("durations", []time.Duration{time.Second}),
				},
			},
			"[ERR] › duration=1s durations=[1s]\n",
		},
		{
			"FieldsTime",
			Entry{
				Fields: []Field{
					Time("time", time.Unix(320836234, 0).UTC()),
				},
			},
			"[ERR] › time=\"Mar  2 09:10:34.000\"\n",
		},
		{
			"FieldsArray",
			Entry{
				Fields: []Field{
					Array("array", &testArrayEncoder{}),
				},
			},
			"[ERR] › array=[42]\n",
		},
		{
			"FieldsObject",
			Entry{
				Fields: []Field{
					Object("object", &testObjectEncoder{}),
				},
			},
			"[ERR] › object={\"username\":\"username\",\"code\":42}\n",
		},
		{
			"FieldsInline",
			Entry{
				Fields: []Field{
					Inline(&testObjectEncoder{}),
					String("extra", "value"),
				},
			},
			"[ERR] › username=username code=42 extra=value\n",
		},
		{
			"FieldsError",
			Entry{
				Fields: []Field{
					Error(&verboseError{"short", "verbose"}),
				},
			},
			"[ERR] › error=short error.verbose=verbose\n",
		},
		{
			"FieldsNilError",
			Entry{
				Fields: []Field{
					NamedError("error", nil),
				},
			},
			"[ERR] › error=<nil>\n",
		},
		{
			"FieldsBytes",
			Entry{
				Fields: []Field{
					Bytes("bytes", []byte{0x42}),
				},
			},
			"[ERR] › bytes=\"Qg==\"\n",
		},
		{
			"FieldsStrings",
			Entry{
				Fields: []Field{
					Strings("strings", []string{"a", "b"}),
				},
			},
			"[ERR] › strings=[a,b]\n",
		},
		{
			"FieldsStringer",
			Entry{
				Fields: []Field{
					Stringer("stringer", time.Second),
				},
			},
			"[ERR] › stringer=1s\n",
		},
		{
			"FieldsNilStringer",
			Entry{
				Fields: []Field{
					Stringer("stringer", nil),
				},
			},
			"[ERR] › stringer=nil\n",
		},
		{
			"FieldsFormatter",
			Entry{
				Fields: []Field{
					Formatter("fmt", "%d", 42),
				},
			},
			"[ERR] › fmt=42\n",
		},
		{
			"FieldsAny",
			Entry{
				Fields: []Field{
					Any("any", &struct{ Field string }{Field: "42"}),
				},
			},
			"[ERR] › any={\"Field\":\"42\"}\n",
		},
		{
			"FieldsGroup",
			Entry{
				Fields: []Field{
					Group("request", String("id", "abc"), Int("status", 200)),
				},
			},
			"[ERR] › request.id=abc request.status=200\n",
		},
		{
			"FieldsGroupEmpty",
			Entry{
				Fields: []Field{
					Group("empty"),
				},
			},
			"[ERR]\n",
		},
		{
			"FieldsGroupNested",
			Entry{
				Fields: []Field{
					Group("outer", String("a", "1"), Group("inner", Int("b", 2))),
				},
			},
			"[ERR] › outer.a=1 outer.inner.b=2\n",
		},
		{
			"FieldsLoggerBag",
			Entry{
				LoggerBag: NewBag(Int("int", 42)),
			},
			"[ERR] › int=42\n",
		},
		{
			"FieldsLoggerBagFirst",
			Entry{
				LoggerBag: NewBag(Int("int", 42)),
				Fields:    []Field{String("string", "42")},
			},
			"[ERR] › int=42 string=42\n",
		},
		{
			"WithGroup",
			Entry{
				LoggerBag: NewBag(String("a", "1")).WithGroup("http").With(String("method", "GET")),
				Fields:    []Field{Int("status", 200)},
			},
			"[ERR] › a=1 http.method=GET http.status=200\n",
		},
		{
			"WithGroupNested",
			Entry{
				LoggerBag: NewBag().WithGroup("http").WithGroup("request").With(String("path", "/api")),
				Fields:    []Field{Int("status", 200)},
			},
			"[ERR] › http.request.path=/api http.request.status=200\n",
		},
		{
			"WithGroupNoFields",
			Entry{
				LoggerBag: NewBag().WithGroup("http"),
				Fields:    []Field{Int("status", 200)},
			},
			"[ERR] › http.status=200\n",
		},
		{
			"WithGroupAndWith",
			Entry{
				LoggerBag: NewBag().WithGroup("http").With(String("method", "GET")).With(String("path", "/api")),
				Fields:    []Field{Int("status", 200)},
			},
			"[ERR] › http.method=GET http.path=/api http.status=200\n",
		},
		{
			"WithGroupEmpty",
			Entry{
				LoggerBag: NewBag().WithGroup("http"),
			},
			"[ERR]\n",
		},
		{
			"WithGroupNestedEmpty",
			Entry{
				LoggerBag: NewBag().WithGroup("http").WithGroup("request"),
			},
			"[ERR]\n",
		},
		{
			"WithGroupPartiallyEmpty",
			Entry{
				LoggerBag: NewBag().WithGroup("http").With(String("host", "localhost")).WithGroup("request"),
			},
			"[ERR] › http.host=localhost\n",
		},
		{
			"StringWithSpaces",
			Entry{
				Fields: []Field{String("msg", "hello world")},
			},
			"[ERR] › msg=\"hello world\"\n",
		},
		{
			"MessageAndFields",
			Entry{
				Text:   "request handled",
				Fields: []Field{String("method", "GET"), Int("status", 200)},
			},
			"[ERR] request handled › method=GET status=200\n",
		},
	}

	// Color test: full message with all elements.
	t.Run("FullColorOutput", func(t *testing.T) {
		colorEnc := NewTextEncoder(TextEncoderConfig{
			DisableFieldTime:   true,
			DisableFieldCaller: true,
		})
		e := Entry{
			Level:      LevelInfo,
			LoggerName: "runvm",
			Text:       "started processing task",
			LoggerBag: NewBag(
				String("dc-name", "za01-cloud"),
			),
			Fields: []Field{
				String("task-type", "runvm_vm_finalize"),
				Int("status", 200),
				Bool("ok", true),
				Duration("elapsed", 42*time.Millisecond),
			},
		}
		b, err := colorEnc.Encode(e)
		require.NoError(t, err)
		got := b.String()
		b.Free()

		// Verify structure: [level] name: message › fields
		assert.Contains(t, got, "[")          // level bracket
		assert.Contains(t, got, "INF")        // level text
		assert.Contains(t, got, "]")          // level bracket
		assert.Contains(t, got, "runvm:")     // logger name
		assert.Contains(t, got, "started processing task") // message
		assert.Contains(t, got, "›")          // field separator
		assert.Contains(t, got, "dc-name")    // bag field key
		assert.Contains(t, got, "za01-cloud") // bag field value
		assert.Contains(t, got, "task-type")  // entry field key
		assert.Contains(t, got, "200")        // numeric value
		assert.Contains(t, got, "true")       // bool value
		assert.Contains(t, got, "42ms")       // duration value

		// Verify ANSI codes present (not NoColor):
		assert.Contains(t, got, "\x1b[")      // has escape sequences
		assert.Contains(t, got, "\x1b[0;2m")  // dim (brackets, separators)
		assert.Contains(t, got, "\x1b[1;36m") // bold cyan (INF)
		assert.Contains(t, got, "\x1b[1m")    // bold (message)
		assert.Contains(t, got, "\x1b[0;2;3m") // dim italic (logger name)
		assert.Contains(t, got, "\x1b[94;3m") // bright blue italic (field keys)
		assert.Contains(t, got, "\x1b[32m")   // green (numeric values)

		t.Logf("output:\n%s", got)
	})

	enc := NewTextEncoder(TextEncoderConfig{
		NoColor:          true,
		DisableFieldTime: true,
	})

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := enc.Encode(tc.entry)
			require.NoError(t, err)

			if tc.golden != "" {
				assert.Equal(t, tc.golden, b.String())
			} else {
				// CallerPC: line number is dynamic, just check key presence.
				assert.Contains(t, b.String(), "→ "+pkgDir+"/textencoder_test.go:")
			}
			b.Free()
		})
	}
}

func TestTextEncoderBuilder(t *testing.T) {
	enc := Text().NoColor().DisableTime().DisableLevel().DisableMsg().DisableName().DisableCaller().Build()
	require.NotNil(t, enc)

	e := Entry{
		Text:       "hello",
		Level:      LevelInfo,
		LoggerName: "test",
		Fields:     []Field{String("k", "v")},
	}
	b, err := enc.Encode(e)
	require.NoError(t, err)
	got := b.String()
	b.Free()

	// All standard fields disabled, only entry fields should appear.
	assert.NotContains(t, got, "[INF]")
	assert.NotContains(t, got, "hello")
	assert.NotContains(t, got, "test:")
	assert.Contains(t, got, "k=v")
}

func TestTextEncoderBuilderDefaults(t *testing.T) {
	// Build with no options — should produce valid output with color.
	enc := Text().Build()
	b, err := enc.Encode(Entry{Text: "msg", Level: LevelWarn})
	require.NoError(t, err)
	got := b.String()
	b.Free()

	assert.Contains(t, got, "WRN")
	assert.Contains(t, got, "msg")
	assert.Contains(t, got, "\x1b[") // ANSI codes present
}

func TestTextEncoderBuilderCustomEncoders(t *testing.T) {
	customTime := func(t time.Time, te TypeEncoder) {
		te.EncodeTypeString("CUSTOM_TIME")
	}
	customDuration := func(d time.Duration, te TypeEncoder) {
		te.EncodeTypeString("CUSTOM_DUR")
	}
	customLevel := func(l Level, te TypeEncoder) {
		te.EncodeTypeString("LVL")
	}
	customCaller := func(pc uintptr, te TypeEncoder) {
		te.EncodeTypeString("CUSTOM_CALLER")
	}
	customError := func(k string, err error, fe FieldEncoder) {
		fe.EncodeFieldString(k, "CUSTOM_ERR:"+err.Error())
	}

	enc := Text().
		NoColor().
		EncodeTime(customTime).
		EncodeDuration(customDuration).
		EncodeLevel(customLevel).
		EncodeCaller(customCaller).
		EncodeError(customError).
		Build()

	e := Entry{
		Text:     "test",
		Level:    LevelError,
		Time:     time.Now(),
		CallerPC: CallerPC(0),
		Fields: []Field{
			Duration("d", time.Second),
			NamedError("err", &verboseError{"oops", "detail"}),
		},
	}
	b, err := enc.Encode(e)
	require.NoError(t, err)
	got := b.String()
	b.Free()

	assert.Contains(t, got, "CUSTOM_TIME")
	assert.Contains(t, got, "LVL")
	assert.Contains(t, got, "CUSTOM_DUR")
	assert.Contains(t, got, "CUSTOM_CALLER")
	assert.Contains(t, got, "CUSTOM_ERR:oops")
}

type nestedTestObject struct{}

func (nestedTestObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldString("s", "a \"q\"")
	e.EncodeFieldDuration("d", time.Second)
	e.EncodeFieldTime("t", time.Unix(320000000, 0).UTC())
	e.EncodeFieldError("err", errors.New("boom"))
	e.EncodeFieldObject("inner", &testObjectEncoder{})
	e.EncodeFieldArray("arr", nestedTestArray{})
	e.EncodeFieldAny("m", map[string]int{"b": 2, "a": 1})
	e.EncodeFieldStrings("ss", []string{"x", "y"})
	return nil
}

type nestedTestArray struct{}

func (nestedTestArray) EncodeLogfArray(e TypeEncoder) error {
	e.EncodeTypeInt64(1)
	e.EncodeTypeString("two")
	e.EncodeTypeObject(&testObjectEncoder{})
	e.EncodeTypeArray(&testArrayEncoder{})
	e.EncodeTypeAny([]int{3, 4})
	e.EncodeTypeAny(make(chan int))
	e.EncodeTypeDuration(time.Millisecond)
	return nil
}

type failingTestObject struct{}

func (failingTestObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldInt64("n", 1)
	return errors.New("half")
}

// TestTextEncoderNestedGolden pins the JSON rendering of nested values in
// text output: Object, Array and Any at field level, in arrays, inside
// objects, through the TypeEncoder a caller encoder receives, and the
// error paths of each.
func TestTextEncoderNestedGolden(t *testing.T) {
	caller := func(_ uintptr, te TypeEncoder) {
		te.EncodeTypeObject(&testObjectEncoder{})
		te.EncodeTypeArray(&testArrayEncoder{})
		te.EncodeTypeAny(map[string]bool{"k": true})
	}
	timeUTC := func(t time.Time, te TypeEncoder) {
		te.EncodeTypeString(t.UTC().Format(time.RFC3339))
	}
	enc := Text().NoColor().DisableTime().DisableLevel().EncodeCaller(caller).EncodeTime(timeUTC).Build()

	testCases := []struct {
		name   string
		entry  Entry
		golden string
	}{
		{
			"Object",
			Entry{Fields: []Field{Object("o", nestedTestObject{}), Int("after", 1)}},
			`› o={"s":"a \"q\"","d":"1s","t":"1980-02-21T16:53:20Z","err":"boom","inner":{"username":"username","code":42},"arr":[1,"two",{"username":"username","code":42},[42],[3,4],"<logf: json: unsupported type: chan int>","1ms"],"m":{"a":1,"b":2},"ss":["x","y"]} after=1` + "\n",
		},
		{
			"Array",
			Entry{Fields: []Field{Array("a", nestedTestArray{}), Int("after", 1)}},
			`› a=[1,"two",{"username":"username","code":42},[42],[3,4],"<logf: json: unsupported type: chan int>","1ms"] after=1` + "\n",
		},
		{
			"AnyMap",
			Entry{Fields: []Field{Any("m", map[string]interface{}{"z": []int{1}, "a": map[string]int{"x": 1}}), Int("after", 1)}},
			`› m={"a":{"x":1},"z":[1]} after=1` + "\n",
		},
		{
			"AnyStruct",
			Entry{Fields: []Field{Any("s", struct {
				A int
				B []string `json:"b"`
			}{1, []string{"x"}}), Int("after", 1)}},
			`› s={"A":1,"b":["x"]} after=1` + "\n",
		},
		{
			"AnyError",
			Entry{Fields: []Field{Int("before", 1), Any("ch", make(chan int)), Int("after", 1)}},
			`› before=1 chError="json: unsupported type: chan int" after=1` + "\n",
		},
		{
			"ObjectError",
			Entry{Fields: []Field{Object("o", failingTestObject{}), Int("after", 1)}},
			`› o={"n":1} oError=half after=1` + "\n",
		},
		{
			"Consecutive",
			Entry{Fields: []Field{Object("o1", &testObjectEncoder{}), Object("o2", &testObjectEncoder{}), Array("a1", &testArrayEncoder{}), Array("a2", &testArrayEncoder{})}},
			`› o1={"username":"username","code":42} o2={"username":"username","code":42} a1=[42] a2=[42]` + "\n",
		},
		{
			"InGroup",
			Entry{Fields: []Field{Group("g", Object("o", &testObjectEncoder{}), Any("m", map[string]int{"k": 1}))}},
			`› g.o={"username":"username","code":42} g.m={"k":1}` + "\n",
		},
		{
			"Caller",
			Entry{CallerPC: CallerPC(0), Fields: []Field{Int("n", 1)}},
			`› n=1 → {"username":"username","code":42}[42]{"k":true}` + "\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, e := range []Encoder{enc, enc.Clone()} {
				b, err := e.Encode(tc.entry)
				require.NoError(t, err)
				assert.Equal(t, tc.golden, b.String())
				b.Free()
			}
		})
	}
}

type customEncodersObject struct{}

func (customEncodersObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldDuration("d", time.Second)
	e.EncodeFieldError("err", errors.New("boom"))
	e.EncodeFieldArray("arr", customEncodersArray{})
	e.EncodeFieldAny("any", map[string]time.Duration{"d": time.Second})
	return nil
}

type customEncodersArray struct{}

func (customEncodersArray) EncodeLogfArray(e TypeEncoder) error {
	e.EncodeTypeDuration(time.Millisecond)
	e.EncodeTypeDurations([]time.Duration{time.Second})
	e.EncodeTypeObject(customErrorObject{})
	return nil
}

type customErrorObject struct{}

func (customErrorObject) EncodeLogfObject(e FieldEncoder) error {
	e.EncodeFieldError("e", errors.New("inner"))
	return nil
}

// TestTextEncoderNestedCustomEncoders pins that the duration and error
// encoders configured on the text encoder also format durations and errors
// inside nested objects and arrays. Maps passed through Any go through
// encoding/json, which does not use them.
func TestTextEncoderNestedCustomEncoders(t *testing.T) {
	duration := func(d time.Duration, te TypeEncoder) {
		te.EncodeTypeString("DUR<" + d.String() + ">")
	}
	errEnc := func(k string, err error, fe FieldEncoder) {
		fe.EncodeFieldString(k+"_msg", "ERR<"+err.Error()+">")
		fe.EncodeFieldInt64(k+"_len", int64(len(err.Error())))
	}
	enc := Text().NoColor().DisableTime().DisableLevel().
		EncodeDuration(duration).EncodeError(errEnc).Build()

	testCases := []struct {
		name   string
		entry  Entry
		golden string
	}{
		{
			"Object",
			Entry{Fields: []Field{Object("o", customEncodersObject{})}},
			`› o={"d":"DUR<1s>","err_msg":"ERR<boom>","err_len":4,"arr":["DUR<1ms>",["DUR<1s>"],{"e_msg":"ERR<inner>","e_len":5}],"any":{"d":1000000000}}` + "\n",
		},
		{
			"Array",
			Entry{Fields: []Field{Array("a", customEncodersArray{})}},
			`› a=["DUR<1ms>",["DUR<1s>"],{"e_msg":"ERR<inner>","e_len":5}]` + "\n",
		},
		{
			"Any",
			Entry{Fields: []Field{Any("m", map[string]time.Duration{"d": time.Second})}},
			`› m={"d":1000000000}` + "\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			for _, e := range []Encoder{enc, enc.Clone()} {
				b, err := e.Encode(tc.entry)
				require.NoError(t, err)
				assert.Equal(t, tc.golden, b.String())
				b.Free()
			}
		})
	}
}
