package secret_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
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

// afterRead runs then once the grants were read, before their answer is
// used: a take-back between the two reads of GrantedToWorkers.
type afterRead struct {
	secret.Grants
	then func()
}

func (g *afterRead) Principals(ctx context.Context, a permission.Action, resource string) ([]string, error) {
	bots, err := g.Grants.Principals(ctx, a, resource)
	if g.then != nil {
		g.then()
	}
	return bots, err
}

func TestGrantedToWorkers_KeepsASwitchedOffSecretTakenBackAsItReads(t *testing.T) {
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	_, err = participants.CreateBot(t.Context(), participant.NewBot{Name: "ann"})
	require.NoError(t, err)
	permissions := permission.NewService(permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now)
	messages := message.NewService(messagesqlite.New(db), participants, permissions, daemon{}, time.Now)
	grants := &afterRead{Grants: permissions}
	secrets := secret.NewService(sqlite.New(db), &keyring{values: map[string]string{}}, grants, messages, nil)
	h := hub{secrets: secrets}
	id := addHTTP(t, h, "ann")
	require.NoError(t, secrets.SetForWorkers(t.Context(), id, "ann", false))
	grants.then = func() {
		require.NoError(t, permissions.Revoke(t.Context(),
			permission.Grant{Principal: "ann", Action: permission.ActionSecretUse, Resource: id}))
	}

	assert.Empty(t, forWorkers(t, h, "ann"))
}

// A bot that is not allowed a secret it was given, as by its
// organization's decision, lends it to no worker.
func TestGrantedToWorkers_AnswersNothingTheBotIsNotAllowed(t *testing.T) {
	allowed := false
	secrets, _ := withGateway(t, &gateway{held: map[string]kept{}},
		secret.WithCheck(func(context.Context, string, string) (bool, time.Time, error) { return allowed, time.Time{}, nil }))
	added := github(t, secrets, "ann")
	h := hub{secrets: secrets}

	assert.Empty(t, forWorkers(t, h, "ann"))
	allowed = true
	assert.Equal(t, []string{added.ID}, forWorkers(t, h, "ann"))
}
