package place_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestStart_IsRefusedByTheGuardBeforeTheDaemonIsAsked(t *testing.T) {
	client := place.New(nil)
	refused := errors.New("no sandbox")
	client.GuardStarts(func(_ context.Context, name string) error {
		if name == "mira" {
			return refused
		}
		return nil
	})
	t.Setenv("GARAM_BOT_DAEMON_SOCKET", t.TempDir()+"/absent.sock")

	_, err := client.Start(t.Context(), "mira")
	assert.ErrorIs(t, err, refused)
	_, err = client.Start(t.Context(), "nova")
	require.Error(t, err)
	assert.NotErrorIs(t, err, refused)
}

func TestStartOwed_StartsABotTheGuardKeptStoppedAfterAChange(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.Create(t.Context(), botDeclaring("mira", "Reviewer"))
	require.NoError(t, err)
	var refused error
	client.GuardStarts(func(context.Context, string) error { return refused })
	stopped := func() bool {
		read, err := client.Describe(t.Context(), "mira")
		require.NoError(t, err)
		return read.Stopped
	}

	refused = errors.New("the daemon did not answer")
	require.ErrorIs(t, client.SetSoul(t.Context(), "mira", "You review."), refused)
	require.ErrorIs(t, client.StartOwed(t.Context(), "mira"), refused)
	assert.True(t, stopped())
	refused = nil
	require.NoError(t, client.StartOwed(t.Context(), "mira"))
	assert.False(t, stopped())

	_, err = client.Stop(t.Context(), "mira", place.StopNow)
	require.NoError(t, err)
	require.NoError(t, client.StartOwed(t.Context(), "mira"))
	assert.True(t, stopped(), "one its owner stopped stays stopped")
}

func TestSetSoul_LeavesTheRestOfTheBotAsItIs(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.Create(t.Context(), botDeclaring("mira", "Reviewer"))
	require.NoError(t, err)
	require.NoError(t, client.SetModel(t.Context(), "mira", "sonnet"))

	require.NoError(t, client.SetSoul(t.Context(), "mira", "You review."))

	read, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "You review.", read.Settings.Definition.Soul)
	assert.Equal(t, "sonnet", read.Settings.Definition.Model)
	assert.Equal(t, "Reviewer", read.Settings.Definition.Role)
}

func TestRequireSandbox_AnnotatesARunningBotWithoutStoppingIt(t *testing.T) {
	serve(t)
	client := place.New(nil)
	_, err := client.Create(t.Context(), botDeclaring("mira", "Reviewer"))
	require.NoError(t, err)
	before, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	require.NoError(t, client.RequireSandbox(t.Context(), "mira"))
	kept, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	require.NoError(t, client.RequireSandbox(t.Context(), "mira"))
	again, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)

	assert.True(t, kept.RequiresSandbox())
	assert.False(t, before.RequiresSandbox())
	assert.False(t, kept.Stopped)
	assert.Equal(t, "Reviewer", kept.Settings.Definition.Role)
	assert.Equal(t, kept.Revision, again.Revision, "one that requires it is not written again")
}
