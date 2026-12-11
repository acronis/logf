package logf

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultErrorEncoderWithPlainError(t *testing.T) {
	e := errors.New("simple error")
	enc := newTestFieldEncoder()
	DefaultErrorEncoder("error", e, enc)

	assert.EqualValues(t, e.Error(), enc.result["error"])
	assert.EqualValues(t, 1, len(enc.result))
}

func TestDefaultErrorEncoderWithVerboseError(t *testing.T) {
	e := &verboseError{"short", "verbose"}
	enc := newTestFieldEncoder()
	DefaultErrorEncoder("error", e, enc)

	assert.EqualValues(t, 2, len(enc.result))
	assert.EqualValues(t, e.short, enc.result["error"])
	assert.EqualValues(t, e.full, enc.result["error.verbose"])
}

func TestDefaultErrorEncoderWithNil(t *testing.T) {
	enc := newTestFieldEncoder()
	DefaultErrorEncoder("error", nil, enc)

	assert.EqualValues(t, 1, len(enc.result))
	assert.EqualValues(t, "<nil>", enc.result["error"])
}

func TestNewErrorEncoderWithCustomVerboseFieldSuffix(t *testing.T) {
	e := &verboseError{"short", "verbose"}
	enc := newTestFieldEncoder()
	NewErrorEncoder(ErrorEncoderConfig{
		VerboseFieldSuffix: "-verbose",
	})("error", e, enc)

	assert.EqualValues(t, 2, len(enc.result))
	assert.EqualValues(t, e.short, enc.result["error"])
	assert.EqualValues(t, e.full, enc.result["error-verbose"])
}

func TestNewErrorEncoderWithNoVerboseField(t *testing.T) {
	e := &verboseError{"short", "verbose"}
	enc := newTestFieldEncoder()
	NewErrorEncoder(ErrorEncoderConfig{
		NoVerboseField: true,
	})("error", e, enc)

	assert.EqualValues(t, 1, len(enc.result))
	assert.EqualValues(t, e.short, enc.result["error"])
}

// TestDefaultErrorEncoderConcurrentFirstUse checks that the first use of
// the default error encoder is safe from several goroutines. The first use
// happens once per process, and an earlier test usually makes it, so the
// test runs itself again in a fresh process where nothing has used it yet.
func TestDefaultErrorEncoderConcurrentFirstUse(t *testing.T) {
	if os.Getenv("LOGF_TEST_FIRST_USE") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestDefaultErrorEncoderConcurrentFirstUse$", "-test.count=1")
		cmd.Env = append(os.Environ(), "LOGF_TEST_FIRST_USE=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fresh process failed: %v\n%s", err, out)
		}
		return
	}

	enc := JSON().DisableTime().DisableLevel().DisableMsg().Build()
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_ = NewErrorEncoder.Default()
			buf, err := enc.Encode(Entry{Fields: []Field{Error(errors.New("e"))}})
			if err == nil {
				buf.Free()
			}
		}()
	}
	close(start)
	wg.Wait()
}
