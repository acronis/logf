// WriterSlot example: lazy destination initialization.
//
// Start logging immediately, connect the real destination later
// (e.g., after config parsing or service discovery).
package main

import (
	"context"
	"os"

	"github.com/acronis/logf/v2"
)

func main() {
	// Create a slot. Writes before Set are buffered (256 KB by default).
	slot := logf.NewWriterSlot()

	// Logger works immediately — writes go to buffer.
	logger := logf.NewLogger().Output(slot).Build()
	ctx := context.Background()

	logger.Info(ctx, "application starting")
	logger.Info(ctx, "loading config")

	// ... later, after config is parsed and destination is known:
	file, err := os.OpenFile("app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		panic(err)
	}
	defer file.Close()

	// Connect the real destination. Set writes the buffered entries to
	// it first. If the destination will never come (for example, it is
	// disabled in config), call slot.Discard() instead to free the buffer.
	if err := slot.Set(file); err != nil {
		panic(err)
	}

	// From now on, writes go directly to file.
	logger.Info(ctx, "config loaded, logging to file")
	logger.Info(ctx, "ready to serve")
}
