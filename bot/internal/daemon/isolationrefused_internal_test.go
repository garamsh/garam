package daemon

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// A place that fetches engines takes no Bot's isolation off, and a Bot turned off before does not work and
// says why (garam ADR-0502).
func TestIsolationRefused_ABotTurnedOffBeforeDoesNotWorkAndSaysWhy(t *testing.T) {
	s, place, provider, kept := turnedOff(t)
	kept.opts.IsolationRefused = true

	assert.False(t, kept.Unisolated(place.uid))
	entry, err := kept.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	assert.False(t, entry.Unisolatable)
	assert.True(t, entry.IsolationOff, "the choice is there to take back")
	kept.mu.Lock()
	bot, ok := kept.botLocked("ada")
	require.True(t, ok)
	assert.Equal(t, v1alpha1.ReasonIsolationRefused, kept.waitReasonLocked(bot))
	kept.mu.Unlock()

	key := newKey(t)
	status, _ := acquire(t, s, place, key)
	assert.NotEqual(t, http.StatusOK, status)
	made, err := provider.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, made)

	kept.opts.Unisolates = func(string) bool { return false }
	acquired(t, s, place, key)
	made, err = provider.List(t.Context())
	require.NoError(t, err)
	require.Len(t, made, 1, "turned on again, it works")
	assert.NotEqual(t, "true", made[0].Spec.Labels[hostworkspace.LabelUnisolated])
}
