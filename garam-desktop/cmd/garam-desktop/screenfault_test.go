package main

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLogScreenFault_NamesTheScreenAndKindAndNoText(t *testing.T) {
	var written bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&written, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })

	logScreenFault(map[string]any{"screen": "settings/permissions", "kind": "RangeError"})
	logScreenFault(map[string]any{"screen": "chat", "kind": "token=s3cret is not valid", "message": "s3cret"})

	assert.Contains(t, written.String(), "screen=settings/permissions kind=RangeError")
	assert.Contains(t, written.String(), "screen=chat kind=other")
	assert.NotContains(t, written.String(), "s3cret")
}
