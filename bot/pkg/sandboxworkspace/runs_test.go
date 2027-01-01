package sandboxworkspace

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func TestRuns_AreKeptOnTheSandboxOverAStopAndANewWorkload(t *testing.T) {
	p, f := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	kept, err := p.Runs(ctx, "ws")
	require.NoError(t, err)
	assert.Empty(t, kept)

	require.NoError(t, p.SetRuns(ctx, "ws", "", "one"))
	_, err = p.Stop(ctx, "ws", 0)
	require.NoError(t, err)
	changed := testSpec()
	changed.Env = map[string]string{"A": "b"}
	_, _, err = p.Create(ctx, "ws", changed)
	require.NoError(t, err)

	kept, err = p.Runs(ctx, "ws")
	require.NoError(t, err)
	assert.Equal(t, "one", kept)
	assert.Equal(t, "one", annotationsOf(t, f, "ws")["bot.garam.sh/runs"])
}

func TestSetRuns_RefusesToWriteOverWhatAnotherWrote(t *testing.T) {
	p, _ := newTestProvider(t)
	ctx := context.Background()
	_, _, err := p.Create(ctx, "ws", testSpec())
	require.NoError(t, err)
	require.NoError(t, p.SetRuns(ctx, "ws", "", "one"))

	require.ErrorIs(t, p.SetRuns(ctx, "ws", "", "two"), v1alpha1.ErrConflict)

	kept, err := p.Runs(ctx, "ws")
	require.NoError(t, err)
	assert.Equal(t, "one", kept)
	require.NoError(t, p.SetRuns(ctx, "ws", "one", "two"))
}

func TestRuns_OfAWorkspaceItDoesNotHoldAreNotFound(t *testing.T) {
	p, _ := newTestProvider(t)
	_, err := p.Runs(context.Background(), "ws")
	require.ErrorIs(t, err, v1alpha1.ErrNotFound)
	require.ErrorIs(t, p.SetRuns(context.Background(), "ws", "", "one"), v1alpha1.ErrNotFound)
}
