package logf

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSlogKeepsEmptyKeyAttrs(t *testing.T) {
	var out bytes.Buffer
	enc := JSON().DisableTime().DisableLevel().DisableCaller().Build()
	l := slog.New(NewSlogHandler(NewSyncHandler(LevelDebug, &out, enc))).
		With(slog.String("", "w"))

	l.LogAttrs(context.Background(), slog.LevelInfo, "m",
		slog.String("", "v"),
		slog.Group("g", slog.String("", "z")),
		slog.Attr{},
		slog.Group("empty"),
		slog.Group("onlyzero", slog.Attr{}),
		slog.Group("", slog.Int("inline", 1)),
	)

	assert.Equal(t, `{"msg":"m","":"w","":"v","g":{"":"z"},"inline":1}`+"\n", out.String())
}
