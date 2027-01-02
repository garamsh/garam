package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRemoteDevices_ReachTheChatsWorkers(t *testing.T) {
	var stopped string
	h := servedHub(Hub{}, RemoteDevicesParts{StopWorkers: func(_ context.Context, bot, _ string) error {
		stopped = bot
		return nil
	}})

	require.NotNil(t, h.workers, "a stop from another device stops the workers")
	require.NoError(t, h.workers(t.Context(), "scout", "scout"))
	assert.Equal(t, "scout", stopped)
}
