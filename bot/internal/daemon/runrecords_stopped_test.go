package daemon_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// The chat of a Bot stopped to be deleted is deleted with it (MSG-13).
func TestRunRecords_ForgetsOfAStoppedBot(t *testing.T) {
	svc, _ := sinkPlace(t)
	entry, err := svc.SetStopped("ada", true)
	require.NoError(t, err)
	require.True(t, entry.Stopped)
	_, assigned, err := svc.AccessBot("ada")
	require.NoError(t, err)
	require.False(t, assigned, "a stopped Bot is answered no access")

	kept, err := daemon.NewRunRecords(svc, nil).Forget(t.Context(), "ada", daemon.Forgotten{Runs: []string{"m1"}})

	require.NoError(t, err)
	assert.Empty(t, kept)
	_, err = svc.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
}
