package app_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// The page reads what the services answer by key, and its tests stand a
// stub in for the core, so the keys are checked here (frontend/src/hub.ts).
func TestAnswers_CarryTheKeysThePageReads(t *testing.T) {
	sent := []string{"id", "sender", "recipient", "body", "sentAt"}
	tests := []struct {
		name   string
		answer any
		keys   []string
	}{
		{"settings", permission.Settings{}, []string{"botToBot", "mailsPerHour", "wakeDepth", "wakes"}},
		{"mail", message.Mail{}, append(slices.Clone(sent), "read")},
		{"held message", message.Message{}, sent},
		{"entry", message.Entry{}, append(slices.Clone(sent), "repliedTo", "task")},
		{"grant request", message.Request{}, []string{"id", "principal", "action", "resource"}},
		{"participant", participant.Participant{}, []string{"id", "kind", "name", "role", "soul"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(tt.answer)
			require.NoError(t, err)
			var fields map[string]any
			require.NoError(t, json.Unmarshal(raw, &fields))

			assert.Subset(t, slices.Collect(maps.Keys(fields)), tt.keys)
		})
	}
}
