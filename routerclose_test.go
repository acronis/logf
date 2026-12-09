package logf

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A writer shared by two routes is owned by one of them and only written by
// the other. Closing must not touch it after the owner has closed it,
// whichever route comes first.
func TestRouterCloseSyncsSharedWriterBeforeClosingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	f, err := os.Create(path)
	require.NoError(t, err)

	h, closeFn, err := NewRouter().
		Route(JSON().Build(), OutputCloser(LevelDebug, f)).
		Route(JSON().Build(), Output(LevelDebug, f)).
		Build()
	require.NoError(t, err)

	require.NoError(t, h.Handle(context.Background(), Entry{Level: LevelInfo, Text: "hello"}))
	require.NoError(t, closeFn())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, 2, bytes.Count(data, []byte("\n")))
}
