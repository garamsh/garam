package main

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRun_DoesNotStartWithoutASpecThatSaysWhereTheComputerIs(t *testing.T) {
	brain := `{"name":"brain","brain":{"settings":{}}}`
	for name, tt := range map[string]struct{ spec, says string }{
		"not set":            {"", "ADAM_SPEC is not set"},
		"unreadable":         {"{", "ADAM_SPEC: the body's spec"},
		"no computer plugin": {`{"plugins":[` + brain + `]}`, `ADAM_SPEC: the body's spec has no plugin "computer"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(specVariable, tt.spec)

			err := run(t.Context(), []string{"--body=/var/lib/adam", "--gateway=/gateway.sock"}, slog.New(slog.DiscardHandler))

			assert.ErrorContains(t, err, tt.says)
		})
	}
}
