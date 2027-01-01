package connectors_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func forWorkers(t *testing.T, h hub, bot string) []string {
	t.Helper()
	granted, err := h.connectors.GrantedToWorkers(t.Context(), bot)
	require.NoError(t, err)
	ids := []string{}
	for _, c := range granted {
		ids = append(ids, c.ID)
	}
	return ids
}

func addGiven(t *testing.T, h hub) string {
	t.Helper()
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "Notes", ServerURL: "https://example.com/mcp"})
	require.NoError(t, err)
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	return added.ID
}

func TestForWorkers_IsOnAtFirstAndOffKeepsTheConnectorFromWorkers(t *testing.T) {
	h, path := seeded(t)
	id := addGiven(t, h)
	assert.Equal(t, []string{id}, forWorkers(t, h, "ann"))

	require.NoError(t, h.connectors.SetForWorkers(t.Context(), id, "ann", false))

	again := open(t, path, h.keyring)
	assert.Empty(t, forWorkers(t, again, "ann"))
	listed, err := again.connectors.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, []string{"ann"}, listed[0].KeptFromWorkers)

	require.NoError(t, again.connectors.SetForWorkers(t.Context(), id, "ann", true))
	assert.Equal(t, []string{id}, forWorkers(t, again, "ann"))
}

func TestForWorkers_StartsOnAgainAfterTheGrantWent(t *testing.T) {
	h, _ := seeded(t)
	id := addGiven(t, h)
	require.NoError(t, h.connectors.SetForWorkers(t.Context(), id, "ann", false))

	require.NoError(t, h.connectors.TakeBack(t.Context(), id, "ann"))
	assert.Empty(t, forWorkers(t, h, "ann"))
	require.ErrorIs(t, h.connectors.SetForWorkers(t.Context(), id, "ann", false), permission.ErrNotGiven)
	require.NoError(t, h.connectors.Give(t.Context(), id, "ann"))

	assert.Equal(t, []string{id}, forWorkers(t, h, "ann"))
}

func TestForWorkers_AConnectionOfTheOrganizationHasTheSameSwitch(t *testing.T) {
	h, path := seeded(t)
	// A personal connector of the same name is another thing.
	id := addGiven(t, h)
	off, err := h.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, off)

	require.NoError(t, h.connectors.SetConnectionForWorkers(t.Context(), id, "ann", false))
	require.NoError(t, h.connectors.TakeBack(t.Context(), id, "ann"))

	again := open(t, path, h.keyring)
	off, err = again.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Equal(t, []string{id}, off)

	require.NoError(t, again.connectors.SetConnectionForWorkers(t.Context(), id, "ann", true))
	off, err = again.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, off)
}
