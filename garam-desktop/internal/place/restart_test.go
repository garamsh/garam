package place_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestRestart_StartsTheBotOnlyAfterItHasBeenStoppedForTheRemovalTime(t *testing.T) {
	daemon := serve(t)
	addBot(t, daemon, "mira", "Game Lead")
	var waited time.Duration
	var during []place.Bot
	var client *place.Client
	client = place.New(func(ctx context.Context, d time.Duration) error {
		waited = d
		var err error
		during, err = client.Bots(ctx)
		return err
	})

	require.NoError(t, client.Restart(t.Context(), "mira"))

	assert.Equal(t, 5*time.Second, waited)
	require.Len(t, during, 1)
	assert.True(t, during[0].Stopped)
	after, err := client.Bots(t.Context())
	require.NoError(t, err)
	assert.False(t, after[0].Stopped)
}
