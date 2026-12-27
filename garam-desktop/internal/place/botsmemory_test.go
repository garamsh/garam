package place_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

func TestSetBotsMemory_SetsThePlacesLimitAndReadsItBack_PLACE4(t *testing.T) {
	// The limit is the place owner's to set.
	serveHandler(t, reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}}).Handler())
	client := place.New(nil)
	before, err := client.Daemon(t.Context())
	require.NoError(t, err)
	require.NotNil(t, before.BotsMemory)

	require.NoError(t, client.SetBotsMemory(t.Context(), 4<<30))

	after, err := client.Daemon(t.Context())
	require.NoError(t, err)
	assert.Equal(t, uint64(4<<30), after.BotsMemory.LimitBytes)

	require.NoError(t, client.SetBotsMemory(t.Context(), 0))
	after, err = client.Daemon(t.Context())
	require.NoError(t, err)
	assert.Equal(t, before.BotsMemory.DefaultBytes, after.BotsMemory.LimitBytes)

	assert.ErrorContains(t, client.SetBotsMemory(t.Context(), 1), "limitBytes is from")
}
