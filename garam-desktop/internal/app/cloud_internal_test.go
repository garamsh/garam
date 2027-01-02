package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
	"github.com/garamsh/garam/garam-desktop/internal/cloudkey"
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

// leftSecrets is the secrets of a cloud in use, which fail to leave it.
type leftSecrets struct {
	secret.Service
	used secret.Cloud
}

func (s leftSecrets) Cloud(context.Context) (secret.Cloud, error) { return s.used, nil }

func (leftSecrets) LeaveCloud(context.Context) error { return errors.New("the gateway keeps it") }

type droppedKeys struct {
	CloudKeys
	drops int
}

func (k *droppedKeys) Drop() { k.drops++ }

func TestCloud_TheKeyIsDroppedWhereNoBotWantsIt(t *testing.T) {
	keys := &droppedKeys{}
	_, err := NewCloudService(leftSecrets{}, nil, keys, nil).Leave(t.Context())
	assert.ErrorContains(t, err, "the gateway keeps it")
	assert.Equal(t, 1, keys.drops, "a leave that fails")

	for name, used := range map[string]secret.Cloud{
		"not in use":          {},
		"gone from settings":  {InUse: true, Gone: true},
		"unusable as set now": {InUse: true, Unusable: "signsInAnotherWay"},
	} {
		keys := &droppedKeys{}
		followCloud(t.Context(), leftSecrets{used: used}, keys)
		assert.Equal(t, 1, keys.drops, name)
	}
}

func TestCloudOf_AFoundryBesideAnotherCloudIsOneOfSeveral(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(`{"env": {
		"CLAUDE_CODE_USE_FOUNDRY": "1", "ANTHROPIC_FOUNDRY_RESOURCE": "team-east", "ANTHROPIC_FOUNDRY_API_KEY": "made-up",
		"ANTHROPIC_DEFAULT_OPUS_MODEL": "our-opus", "CLAUDE_CODE_USE_BEDROCK": "1", "AWS_REGION": "eu-west-1",
		"AWS_BEARER_TOKEN_BEDROCK": "made-up"}}`), 0o600))
	of := func() (string, error) { return home, nil }

	found, err := CloudOf(of, cloudkey.New(of, time.Now))()

	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, secret.ProviderBedrock, found.Provider)
	assert.Equal(t, string(claudesettings.SeveralClouds), found.Unusable)
}
