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

// cloudHub is a hub of ann and bob on a gateway in p, whose settings
// name what settings points at, with a keyring that keeps nothing.
type cloudHub struct {
	secret.Service
	p        *place
	keys     *keyring
	settings *secret.CloudSettings
	fails    error
	path     string
}

func cloudOf(t *testing.T) *cloudHub {
	t.Helper()
	h := &cloudHub{p: placeOf(t), keys: &keyring{absent: true, values: map[string]string{}}, path: filepath.Join(t.TempDir(), "hub.db"),
		settings: &secret.CloudSettings{Provider: secret.ProviderFoundry, Resource: "Team-East", Key: foundryKey, Models: []string{"our-opus", "our-haiku"}}}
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
		secret.WithCloud(func() (*secret.CloudSettings, error) { return h.settings, h.fails }))
	return h
}

func (h *cloudHub) state(t *testing.T) secret.Cloud {
	t.Helper()
	got, err := h.Cloud(t.Context())
	require.NoError(t, err)
	return got
}

func TestCloud_IsShownAndGivenToNoBotUntilItIsChosen(t *testing.T) {
	h := cloudOf(t)
	require.NoError(t, h.SyncGateway(t.Context()))

	assert.Equal(t, secret.Cloud{Provider: secret.ProviderFoundry, Where: "team-east"}, h.state(t))
	require.NoError(t, h.GiveCloud(t.Context(), "ann"))

	assert.Empty(t, h.p.models(t, "ann"))
	listed, err := h.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed)
	_, err = h.Add(t.Context(), secret.NewSecret{Name: "f", Value: "v", Kind: secret.KindModel, Provider: secret.ProviderFoundry,
		AllowedModels: []string{"m"}, Sites: []string{"evil.example"}})
	require.ErrorIs(t, err, secret.ErrKind, "nobody types one in")
}

func TestUseCloud_HasTheBotsReachTheOneResourceByAStandIn(t *testing.T) {
	h := cloudOf(t)

	require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))
	assert.Equal(t, secret.Cloud{Provider: secret.ProviderFoundry, Where: "team-east", InUse: true}, h.state(t))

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

	require.NoError(t, h.GiveCloud(t.Context(), "bob"), "a bot made later")
	assert.Len(t, h.p.models(t, "bob"), 1)
	require.NoError(t, h.TakeCloud(t.Context(), "bob"))
	assert.Empty(t, h.p.models(t, "bob"))
	assert.Len(t, h.p.models(t, "ann"), 1)
	require.NoError(t, h.LeaveCloud(t.Context()))
	assert.Empty(t, h.p.models(t, "ann"))
	assert.Empty(t, h.p.table.Load().Secrets)
	assert.Equal(t, secret.Cloud{Provider: secret.ProviderFoundry, Where: "team-east"}, h.state(t))
}

// A bot's engine takes the first key the gateway lists of its provider.
func TestUseCloud_LeavesABotWithAKeyOfItsOwnOnThat(t *testing.T) {
	h := cloudOf(t)
	h.keys.absent = false
	own, err := h.Add(t.Context(), secret.NewSecret{Name: "z own", Value: "v", Kind: secret.KindModel, Provider: secret.ProviderAnthropic,
		AllowedModels: []string{"m"}})
	require.NoError(t, err)
	require.Greater(t, own.ID, "claude-code-cloud")
	require.NoError(t, h.Give(t.Context(), own.ID, "ann"))

	require.NoError(t, h.UseCloud(t.Context(), []string{"ann", "bob"}))

	models := h.p.models(t, "ann")
	require.Len(t, models, 1)
	assert.Equal(t, secret.GatewayName(own.ID, "ann"), models[0].Secret)
	assert.Len(t, h.p.models(t, "bob"), 1)
	listed, err := h.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, own.ID, listed[0].ID)

	// Where its own key cannot be used, it waits for that and takes no
	// other, whichever cloud it is.
	h.keys.values = map[string]string{}
	waits := []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}
	for _, settings := range []*secret.CloudSettings{h.settings, &bedrock, &vertex} {
		h.settings = settings
		require.NoError(t, h.UseCloud(t.Context(), []string{"ann", "bob"}))
		assert.Equal(t, waits, h.p.models(t, "ann"))
		assert.Empty(t, h.p.models(t, "bob")[0].Missing)
		hosts, err := egresssocket.ReadHosts(h.p.dir, "ann")
		require.NoError(t, err)
		assert.Empty(t, hosts)
	}
	h.settings = nil
	require.NoError(t, h.SyncGateway(t.Context()))
	assert.Equal(t, waits, h.p.models(t, "bob"))
}

// Another cloud takes the place of the one before in one step, so no
// bot is without a key between them and starts on a login.
func TestUseCloud_HasTheBotsGoFromOneCloudToAnotherAtOnce(t *testing.T) {
	h := cloudOf(t)
	require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))
	before := h.p.models(t, "ann")[0].Placeholder
	project := vertex
	project.Project = "another-project"
	for _, settings := range []secret.CloudSettings{bedrock, vertex, project} {
		h.settings = &settings
		require.True(t, h.state(t).Gone)

		require.NoError(t, h.UseCloud(t.Context(), nil))

		models := h.p.models(t, "ann")
		require.Len(t, models, 1)
		assert.Equal(t, before, models[0].Placeholder)
		assert.Equal(t, settings.Project, models[0].Cloud.Project)
		assert.False(t, h.state(t).Gone)
		listed, err := h.List(t.Context())
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, settings.Provider, listed[0].Provider)
		_, err = h.Change(t.Context(), listed[0].ID, secret.Change{Name: "renamed"})
		require.NoError(t, err)
		assert.False(t, h.state(t).Gone, "a new name is no other cloud")
	}
}

// The key is in the settings alone: neither the hub nor a file the
// daemon reads for a bot has it.
func TestUseCloud_KeepsTheKeyNowhere(t *testing.T) {
	h := cloudOf(t)
	require.NoError(t, h.UseCloud(t.Context(), []string{"ann", "bob"}))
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

func TestCloud_FollowsTheSettings(t *testing.T) {
	h := cloudOf(t)
	require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))
	sealed := h.p.table.Load().Secrets[0].Sealed

	h.settings = &secret.CloudSettings{Provider: secret.ProviderFoundry, Resource: "team-east", Key: "another", Models: []string{"newer"}}
	_, err := h.Bindings(t.Context())
	require.NoError(t, err)
	h.state(t)
	assert.Equal(t, []string{"newer"}, h.p.models(t, "ann")[0].Runs)
	assert.Equal(t, []string{"newer"}, h.p.table.Load().Secrets[0].LLM.AllowedModels)
	assert.False(t, bytes.Equal([]byte(sealed), []byte(h.p.table.Load().Secrets[0].Sealed)))

	// Neither another resource nor none is one the person chose, and
	// the bot is told that its key is gone, so it runs on no login in
	// its place.
	other := &secret.CloudSettings{Provider: secret.ProviderFoundry, Resource: "elsewhere", Key: "k", Models: []string{"m"}}
	for name, change := range map[string]func(){
		"another": func() { h.settings, h.fails = other, nil },
		"none":    func() { h.settings, h.fails = nil, nil },
		"unread":  func() { h.settings, h.fails = nil, assert.AnError },
	} {
		change()
		assert.Equal(t, secret.Cloud{Provider: secret.ProviderFoundry, Where: "team-east", InUse: true, Gone: true}, h.state(t), name)
		assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}, h.p.models(t, "ann"), name)
		assert.Empty(t, h.p.table.Load().Secrets, name)
	}

	h.settings, h.fails = nil, nil
	require.ErrorIs(t, h.UseCloud(t.Context(), []string{"ann"}), secret.ErrNoCloud)
	h.settings = other
	require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))
	assert.Equal(t, []string{"elsewhere.services.ai.azure.com"}, h.p.table.Load().Secrets[0].Hosts)
	assert.Equal(t, secret.Cloud{Provider: secret.ProviderFoundry, Where: "elsewhere", InUse: true}, h.state(t))
}

var (
	bedrock = secret.CloudSettings{Provider: secret.ProviderBedrock, Region: "eu-west-1", Key: "made-up-token", Models: []string{"eu.anthropic.claude-sonnet-5-6"}}
	vertex  = secret.CloudSettings{Provider: secret.ProviderVertex, Region: "global", Project: "our-project", Key: "made-up-token", Models: []string{"claude-sonnet-5-6"}}
)

// The engine asks these itself, so the gateway puts the key in the
// bot's own requests to the one host, below the path of its models
// alone.
func TestUseCloud_PutsTheKeyBelowTheModelsOfTheCloudAlone(t *testing.T) {
	for name, c := range map[string]struct {
		settings   secret.CloudSettings
		host, path string
		where      string
		cloud      egresssocket.Cloud
	}{
		"bedrock": {settings: bedrock, host: "bedrock-runtime.eu-west-1.amazonaws.com", path: "/model/", where: "eu-west-1",
			cloud: egresssocket.Cloud{API: "bedrock", BaseURL: "https://bedrock-runtime.eu-west-1.amazonaws.com", Region: "eu-west-1"}},
		"vertex": {settings: vertex, host: "aiplatform.googleapis.com", path: "/v1/projects/our-project/locations/global/publishers/anthropic/models/",
			where: "our-project · global",
			cloud: egresssocket.Cloud{API: "vertex", BaseURL: "https://aiplatform.googleapis.com/v1", Region: "global", Project: "our-project"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := cloudOf(t)
			h.settings = &c.settings
			require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))

			assert.Equal(t, secret.Cloud{Provider: c.settings.Provider, Where: c.where, InUse: true}, h.state(t))
			table := h.p.table.Load()
			require.Len(t, table.Secrets, 1)
			assert.Equal(t, []string{c.host}, table.Secrets[0].Hosts)
			assert.Equal(t, c.path, table.Secrets[0].PathPrefix)
			assert.Nil(t, table.Secrets[0].LLM)
			assert.Equal(t, []string{c.host}, table.Workspaces[0].Hosts)
			assert.Empty(t, table.Workspaces[0].Internal)
			hosts, err := egresssocket.ReadHosts(h.p.dir, "ann")
			require.NoError(t, err)
			assert.Equal(t, []string{c.host}, hosts)
			models := h.p.models(t, "ann")
			require.Len(t, models, 1)
			assert.Equal(t, &c.cloud, models[0].Cloud)
			assert.Equal(t, c.settings.Models, models[0].Runs)
			assert.Equal(t, table.Workspaces[0].Bindings[0].Placeholder, models[0].Placeholder)
			assert.Empty(t, h.p.models(t, "bob"))
			listed, err := h.List(t.Context())
			require.NoError(t, err)
			changed, err := h.Change(t.Context(), listed[0].ID, secret.Change{Name: "n", Limits: secret.Limits{TokensPerDay: 5}})
			require.NoError(t, err)
			assert.Zero(t, changed.Limits, "the gateway counts none")
		})
	}
	eu := vertex
	eu.Region = "eu"
	east := vertex
	east.Region = "us-east5"
	for want, settings := range map[string]secret.CloudSettings{"aiplatform.eu.rep.googleapis.com": eu, "us-east5-aiplatform.googleapis.com": east} {
		h := cloudOf(t)
		h.settings = &settings
		require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))
		assert.Equal(t, []string{want}, h.p.table.Load().Secrets[0].Hosts)
	}
}

func TestCloud_WaitsForTheOwnersSignIn(t *testing.T) {
	h := cloudOf(t)
	out := vertex
	out.Key = ""
	h.settings = &out
	require.ErrorIs(t, h.UseCloud(t.Context(), []string{"ann"}), secret.ErrCloudKey)
	h.settings = &vertex
	require.NoError(t, h.UseCloud(t.Context(), []string{"ann"}))
	sealed := h.p.table.Load().Secrets[0].Sealed

	h.settings = &out
	assert.Equal(t, secret.Cloud{Provider: secret.ProviderVertex, Where: "our-project · global", InUse: true, SignIn: true}, h.state(t))
	assert.Equal(t, []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingValue}}, h.p.models(t, "ann"))
	assert.Empty(t, h.p.table.Load().Secrets)
	hosts, err := egresssocket.ReadHosts(h.p.dir, "ann")
	require.NoError(t, err)
	assert.Empty(t, hosts)

	renewed := vertex
	renewed.Key = "another-token"
	h.settings = &renewed
	assert.False(t, h.state(t).SignIn)
	assert.NotEqual(t, sealed, h.p.table.Load().Secrets[0].Sealed)

	// The project is no part of the host, and another is a new choice.
	other := vertex
	other.Project = "another-project"
	h.settings = &other
	assert.True(t, h.state(t).Gone)
	assert.Empty(t, h.p.table.Load().Secrets)
}
