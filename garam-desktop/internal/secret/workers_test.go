package secret_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// onForWorkers is the switch of a secret newly given.
var onForWorkers = true

// forWorkers is the names of the secrets bot may pick for a worker.
func forWorkers(t *testing.T, h hub, bot string) []string {
	t.Helper()
	granted, err := h.secrets.GrantedToWorkers(t.Context(), bot)
	require.NoError(t, err)
	names := []string{}
	for _, s := range granted {
		names = append(names, s.ID)
	}
	return names
}

// switches is each bot's switch of the secret id as the list answers it.
func switches(t *testing.T, h hub, id string) map[string]*bool {
	t.Helper()
	listed, err := h.secrets.List(t.Context())
	require.NoError(t, err)
	out := map[string]*bool{}
	for _, s := range listed {
		if s.ID != id {
			continue
		}
		for _, u := range s.Uses {
			out[u.Bot] = u.ForWorkers
		}
	}
	return out
}

func addHTTP(t *testing.T, h hub, bots ...string) string {
	t.Helper()
	added, err := h.secrets.Add(t.Context(), secret.NewSecret{Name: "Token", Value: "v", Sites: []string{"example.com"}})
	require.NoError(t, err)
	for _, bot := range bots {
		require.NoError(t, h.secrets.Give(t.Context(), added.ID, bot))
	}
	return added.ID
}

func TestForWorkers_IsOnAtFirstAndOffKeepsOneBotsSecretFromItsWorkers(t *testing.T) {
	h, path := seeded(t, nil)
	id := addHTTP(t, h, "ann", "bob")
	on, off := true, false
	assert.Equal(t, []string{id}, forWorkers(t, h, "ann"))
	assert.Equal(t, map[string]*bool{"ann": &on, "bob": &on}, switches(t, h, id))

	require.NoError(t, h.secrets.SetForWorkers(t.Context(), id, "ann", false))
	require.NoError(t, h.secrets.SetForWorkers(t.Context(), id, "ann", false))

	again := open(t, path, h.keyring, nil)
	assert.Empty(t, forWorkers(t, again, "ann"))
	assert.Equal(t, []string{id}, forWorkers(t, again, "bob"))
	assert.Equal(t, map[string]*bool{"ann": &off, "bob": &on}, switches(t, again, id))

	require.NoError(t, again.secrets.Give(t.Context(), id, "ann"))
	assert.Empty(t, forWorkers(t, again, "ann"), "giving what the bot holds keeps its switch")

	require.NoError(t, again.secrets.SetForWorkers(t.Context(), id, "ann", true))
	assert.Equal(t, []string{id}, forWorkers(t, again, "ann"))
}

func TestForWorkers_StartsOnAgainAfterTheGrantWent(t *testing.T) {
	for name, takeBack := range map[string]func(t *testing.T, h hub, id string){
		"taken back": func(t *testing.T, h hub, id string) {
			require.NoError(t, h.secrets.TakeBack(t.Context(), id, "ann"))
		},
		"forgotten with the bot's disk": func(t *testing.T, h hub, _ string) {
			require.NoError(t, h.secrets.ForgetGrants(t.Context(), "ann"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := seeded(t, nil)
			id := addHTTP(t, h, "ann")
			require.NoError(t, h.secrets.SetForWorkers(t.Context(), id, "ann", false))

			takeBack(t, h, id)
			assert.Empty(t, forWorkers(t, h, "ann"), "a secret the bot does not hold")
			require.NoError(t, h.secrets.Give(t.Context(), id, "ann"))

			assert.Equal(t, []string{id}, forWorkers(t, h, "ann"))
		})
	}
}

func TestForWorkers_AModelKeyHasNoSwitch(t *testing.T) {
	h, _ := seeded(t, nil)
	key, err := h.secrets.Add(t.Context(), secret.NewSecret{
		Name: "Key", Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
		AllowedModels: []string{"claude"}, Value: "sk-ant-api",
	})
	require.NoError(t, err)
	require.NoError(t, h.secrets.Give(t.Context(), key.ID, "ann"))

	assert.Empty(t, forWorkers(t, h, "ann"))
	assert.Equal(t, map[string]*bool{"ann": nil}, switches(t, h, key.ID))
	require.ErrorIs(t, h.secrets.SetForWorkers(t.Context(), key.ID, "ann", false), secret.ErrNoSwitch)
}

func TestSetForWorkers_RefusesABotNotGivenTheSecret(t *testing.T) {
	h, _ := seeded(t, nil)
	id := addHTTP(t, h, "ann")

	require.ErrorIs(t, h.secrets.SetForWorkers(t.Context(), id, "bob", false), permission.ErrNotGiven)
	require.ErrorIs(t, h.secrets.SetForWorkers(t.Context(), "gone", "ann", false), secret.ErrNotFound)
}
