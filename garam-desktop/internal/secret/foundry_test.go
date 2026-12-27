package secret_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"

	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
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

const foundryKey = "made-up-foundry-key"

// foundryHub is a hub of ann and bob on a gateway in p, whose settings
// name what settings points at, with a keyring that keeps nothing.
type foundryHub struct {
	secret.Service
	p        *place
	keys     *keyring
	settings *secret.FoundrySettings
	fails    error
	path     string
}

func foundryOf(t *testing.T) *foundryHub {
	t.Helper()
	h := &foundryHub{p: placeOf(t), keys: &keyring{absent: true, values: map[string]string{}}, path: filepath.Join(t.TempDir(), "hub.db"),
		settings: &secret.FoundrySettings{Resource: "Team-East", Key: foundryKey, Models: []string{"our-opus", "our-haiku"}}}
	db, err := store.Open(t.Context(), h.path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	for _, name := range []string{"ann", "bob"} {
		_, err := participants.CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
	}
	permissions := permission.NewService(permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now)
	messages := message.NewService(messagesqlite.New(db), participants, permissions, daemon{}, time.Now)
	h.Service = secret.NewService(sqlite.New(db), h.keys, permissions, messages, nil,
		secret.WithGateway(h.p.gateway),
		secret.WithFoundry(func() (*secret.FoundrySettings, error) { return h.settings, h.fails }))
	return h
}

func (h *foundryHub) state(t *testing.T) secret.Foundry {
	t.Helper()
	got, err := h.Foundry(t.Context())
	require.NoError(t, err)
	return got
}

func TestFoundry_IsShownAndGivenToNoBotUntilItIsChosen(t *testing.T) {
	h := foundryOf(t)
	require.NoError(t, h.SyncGateway(t.Context()))

	assert.Equal(t, secret.Foundry{Resource: "team-east"}, h.state(t))
	require.NoError(t, h.GiveFoundry(t.Context(), "ann"))

	assert.Empty(t, h.p.models(t, "ann"))
	listed, err := h.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed)
	_, err = h.Add(t.Context(), secret.NewSecret{Name: "f", Value: "v", Kind: secret.KindModel, Provider: secret.ProviderFoundry,
		AllowedModels: []string{"m"}, Sites: []string{"evil.example"}})
	require.ErrorIs(t, err, secret.ErrKind, "nobody types one in")
}

func TestUseFoundry_HasTheBotsReachTheOneResourceByAStandIn(t *testing.T) {
	h := foundryOf(t)

	require.NoError(t, h.UseFoundry(t.Context(), []string{"ann"}))
	assert.Equal(t, secret.Foundry{Resource: "team-east", InUse: true}, h.state(t))

	models := h.p.models(t, "ann")
	require.Len(t, models, 1)
	assert.Equal(t, egresssocket.Model{Provider: "anthropic", Secret: secret.GatewayName("claude-code-cloud", "ann"),
		Placeholder: secret.StandIn("claude-code-cloud", "ann"), Runs: []string{"our-opus", "our-haiku"}}, models[0])
	assert.Empty(t, h.p.models(t, "bob"))
	table := h.p.table.Load()
	require.Len(t, table.Secrets, 1)
	assert.Equal(t, []string{"team-east.services.ai.azure.com"}, table.Secrets[0].Hosts)
	assert.Equal(t, "/anthropic", table.Secrets[0].LLM.BasePath)
	assert.Equal(t, []string{"our-haiku", "our-opus"}, table.Secrets[0].LLM.AllowedModels)
	require.Len(t, table.Workspaces, 1)
	assert.Equal(t, []string{"team-east.services.ai.azure.com"}, table.Workspaces[0].Hosts)
	hosts, err := egresssocket.ReadHosts(h.p.dir, "ann")
	require.NoError(t, err)
	assert.Empty(t, hosts, "the bot's shell is let through to no host for it")

	require.NoError(t, h.GiveFoundry(t.Context(), "bob"), "a bot made later")
	assert.Len(t, h.p.models(t, "bob"), 1)
	require.NoError(t, h.TakeFoundry(t.Context(), "bob"))
	assert.Empty(t, h.p.models(t, "bob"))
	assert.Len(t, h.p.models(t, "ann"), 1)
	require.NoError(t, h.LeaveFoundry(t.Context()))
	assert.Empty(t, h.p.models(t, "ann"))
	assert.Empty(t, h.p.table.Load().Secrets)
	assert.Equal(t, secret.Foundry{Resource: "team-east"}, h.state(t))
}

// A bot's engine takes the first key the gateway lists of its provider.
func TestUseFoundry_LeavesABotWithAKeyOfItsOwnOnThat(t *testing.T) {
	h := foundryOf(t)
	h.keys.absent = false
	own, err := h.Add(t.Context(), secret.NewSecret{Name: "z own", Value: "v", Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
		AllowedModels: []string{"m"}})
	require.NoError(t, err)
	require.Greater(t, own.ID, "claude-code-cloud")
	require.NoError(t, h.Give(t.Context(), own.ID, "ann"))

	require.NoError(t, h.UseFoundry(t.Context(), []string{"ann", "bob"}))

	models := h.p.models(t, "ann")
	require.Len(t, models, 1)
	assert.Equal(t, secret.GatewayName(own.ID, "ann"), models[0].Secret)
	assert.Len(t, h.p.models(t, "bob"), 1)
	listed, err := h.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, own.ID, listed[0].ID)

	// Where its own key cannot be used, it waits for that and takes no other.
	h.keys.values = map[string]string{}
	require.NoError(t, h.SyncGateway(t.Context()))
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}, h.p.models(t, "ann"))
	h.settings = nil
	require.NoError(t, h.SyncGateway(t.Context()))
	assert.Len(t, h.p.models(t, "ann"), 1)
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}, h.p.models(t, "bob"))
}

// The key is in the settings alone: neither the hub nor a file the daemon
// reads for a bot has it.
func TestUseFoundry_KeepsTheKeyNowhere(t *testing.T) {
	h := foundryOf(t)
	require.NoError(t, h.UseFoundry(t.Context(), []string{"ann", "bob"}))
	h.state(t)

	seen := 0
	for _, root := range []string{h.p.dir, filepath.Dir(h.path)} {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			content, err := os.ReadFile(path)
			seen++
			assert.NotContains(t, string(content), foundryKey, path)
			return err
		}))
	}
	assert.Greater(t, seen, 3)
	listed, err := h.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	_, err = h.Change(t.Context(), listed[0].ID, secret.Change{Name: "n", Value: "typed"})
	require.ErrorIs(t, err, secret.ErrKind)
	changed, err := h.Change(t.Context(), listed[0].ID, secret.Change{Name: "n", Sites: []string{"evil.example"},
		AllowedModels: []string{"other"}, Limits: secret.Limits{TokensPerDay: 5}})
	require.NoError(t, err)
	assert.Equal(t, listed[0].Sites, changed.Sites)
	assert.Equal(t, listed[0].AllowedModels, changed.AllowedModels)
	assert.Equal(t, 5, changed.Limits.TokensPerDay)
}

func TestFoundry_FollowsTheSettings(t *testing.T) {
	h := foundryOf(t)
	require.NoError(t, h.UseFoundry(t.Context(), []string{"ann"}))
	sealed := h.p.table.Load().Secrets[0].Sealed

	h.settings = &secret.FoundrySettings{Resource: "team-east", Key: "another", Models: []string{"newer"}}
	_, err := h.Bindings(t.Context())
	require.NoError(t, err)
	h.state(t)
	assert.Equal(t, []string{"newer"}, h.p.models(t, "ann")[0].Runs)
	assert.Equal(t, []string{"newer"}, h.p.table.Load().Secrets[0].LLM.AllowedModels)
	assert.False(t, bytes.Equal([]byte(sealed), []byte(h.p.table.Load().Secrets[0].Sealed)))

	// Neither another resource nor none is one the person chose, and the bot
	// is told that its key is gone, so it runs on no login in its place.
	other := &secret.FoundrySettings{Resource: "elsewhere", Key: "k", Models: []string{"m"}}
	for name, change := range map[string]func(){
		"another": func() { h.settings, h.fails = other, nil },
		"none":    func() { h.settings, h.fails = nil, nil },
		"unread":  func() { h.settings, h.fails = nil, assert.AnError },
	} {
		change()
		assert.Equal(t, secret.Foundry{Resource: "team-east", InUse: true, Gone: true}, h.state(t), name)
		assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}, h.p.models(t, "ann"), name)
		assert.Empty(t, h.p.table.Load().Secrets, name)
	}

	h.settings, h.fails = nil, nil
	require.ErrorIs(t, h.UseFoundry(t.Context(), []string{"ann"}), secret.ErrNoFoundry)
	h.settings, h.fails = other, nil
	require.NoError(t, h.UseFoundry(t.Context(), nil))
	assert.Equal(t, secret.StandIn("claude-code-cloud", "ann"), h.p.models(t, "ann")[0].Placeholder,
		"the bots on the one before are on this one without being given it again")
	assert.Equal(t, []string{"elsewhere.services.ai.azure.com"}, h.p.table.Load().Secrets[0].Hosts)
	assert.Equal(t, secret.Foundry{Resource: "elsewhere", InUse: true}, h.state(t))
}
