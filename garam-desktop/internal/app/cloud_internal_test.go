package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	givenworksqlite "github.com/garamsh/garam/garam-desktop/internal/givenwork/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type unreachableSecrets struct{ secret.Service }

func (unreachableSecrets) TakeAllBack(context.Context, string) error {
	return errors.New("the gateway keeps it")
}

type retired struct {
	participant.Service
	bots []string
}

func (r *retired) Retire(_ context.Context, id string) error {
	r.bots = append(r.bots, id)
	return nil
}

func TestCloudParticipants_ABotWhoseSecretsStayGivenIsNotRetired(t *testing.T) {
	bots := &retired{}
	participants := cloudParticipants{Service: bots, cloud: &lateCloud{secrets: unreachableSecrets{}}}

	err := participants.Retire(t.Context(), "mira")

	assert.ErrorContains(t, err, "the gateway keeps it")
	assert.Empty(t, bots.bots)
}

// TestCardedParticipants_ARetiredBotsGivenWorkSettingGoesWithIt holds that
// a later bot that takes the identifier starts with it off.
func TestCardedParticipants_ARetiredBotsGivenWorkSettingGoesWithIt(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	kept := givenworksqlite.New(db)
	require.NoError(t, kept.Save(t.Context(), "mira", givenwork.Kept{Setting: givenwork.Setting{On: true, Everybody: true}}))
	participants := cardedParticipants{
		Service: &retired{}, cards: &lateCards{},
		wakes: &lateWakes{given: givenwork.NewService(kept, nil, nil, nil, nil, time.Now)},
	}

	require.NoError(t, participants.Retire(t.Context(), "mira"))

	got, err := kept.Of(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, givenwork.Kept{}, got)
}
