package message_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// atWork is the message of a work the daemon runs.
func (h *hub) atWork(t *testing.T, d message.Draft) message.Message {
	t.Helper()
	m, err := h.begin(t, d)
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.StartMessageTask("mira", "report", m.ID))
	h.deliver(t)
	return m
}

func TestOver_IsToldOfATurnThatEnded(t *testing.T) {
	h := newHub(t)
	m := h.atWork(t, byItself["an automation's due time"])
	require.Empty(t, h.over)

	h.finish(t, m.ID, v1alpha1.OutcomeDone)
	h.deliver(t)

	assert.Equal(t, []string{m.ID}, h.over)
}

// The daemon may take long to stop a turn, which is told at the press.
func TestOver_IsToldAsATurnIsAskedToStop(t *testing.T) {
	for name, stop := range map[string]func(*testing.T, *hub, string){
		"by the owner": func(t *testing.T, h *hub, id string) {
			require.NoError(t, h.StopWork(t.Context(), id))
		},
		"by the stop switch": func(t *testing.T, h *hub, _ string) { h.flip(t, true) },
	} {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			m := h.atWork(t, byItself["an automation's due time"])

			stop(t, h, m.ID)

			assert.Contains(t, h.over, m.ID)
		})
	}
}
