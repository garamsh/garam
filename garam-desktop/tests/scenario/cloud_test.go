package scenario_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/cloudkey"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// olderDaemon answers what a daemon does that knows too little of a cloud.
type olderDaemon struct{ models, clouds error }

func (d *olderDaemon) RunsKeyModels(context.Context) error { return d.models }
func (d *olderDaemon) RunsCloudKeys(context.Context) error { return d.clouds }

// The owner's settings of Claude Code name a Foundry resource. No bot runs
// on it until the owner says so, and then every bot on Claude Code does,
// one made or moved to it later among them, and no other.
func TestCloud_TheBotsOnClaudeCodeRunOnItWhereTheOwnerChoosesIt(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, ".claude", "settings.json")
	require.NoError(t, os.Mkdir(filepath.Dir(settings), 0o700))
	written := []byte(`{"env": {"CLAUDE_CODE_USE_FOUNDRY": "1", "ANTHROPIC_FOUNDRY_RESOURCE": "team-east",
		"ANTHROPIC_FOUNDRY_API_KEY": "made-up", "ANTHROPIC_DEFAULT_OPUS_MODEL": "our-opus"}}`)
	require.NoError(t, os.WriteFile(settings, written, 0o600))
	keys := cloudkey.New(func() (string, error) { return home, nil }, time.Now)
	s := beginWith(t, func(parts *app.HubParts) {
		parts.Cloud = app.CloudOf(func() (string, error) { return home, nil }, keys)
	})
	daemon := &olderDaemon{}
	clouds := app.NewCloudService(s.hub.Secrets, s.hub.Participants, keys, daemon)
	make := func(name, harness string, hosts ...string) string {
		made, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: name, Harness: harness, Internet: hosts})
		require.NoError(t, err)
		return made.ID
	}
	// on are the bots that run on the cloud.
	on := func() []string {
		kept, err := s.hub.Secrets.List(t.Context())
		require.NoError(t, err)
		bots := []string{}
		for _, k := range kept {
			for _, use := range k.Uses {
				bots = append(bots, use.Bot)
			}
		}
		return bots
	}
	ann, cody := make("ann", ""), make("cody", "codex", "chatgpt.com")

	found, err := clouds.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east", CanUse: true}}, found)
	assert.Empty(t, on())

	daemon.models = place.ErrDaemonOlder
	_, err = clouds.Use(t.Context())
	require.ErrorIs(t, err, place.ErrDaemonOlder)
	assert.Empty(t, on())
	found, err = clouds.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east"}}, found)
	daemon.models = nil

	found, err = clouds.Use(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east", InUse: true, CanUse: true}}, found)
	assert.Equal(t, []string{ann}, on())
	bob := make("bob", "claude-code")
	assert.Equal(t, []string{ann, bob}, on())
	_, err = s.hub.Participants.SetEngine(t.Context(), cody, "claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{ann, bob, cody}, on())
	_, err = s.hub.Participants.SetEngine(t.Context(), cody, "codex")
	require.NoError(t, err)
	assert.Equal(t, []string{ann, bob}, on())

	found, err = clouds.Leave(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east", CanUse: true}}, found)
	assert.Empty(t, on())
	make("dan", "")
	assert.Empty(t, on())
	now, err := os.ReadFile(settings)
	require.NoError(t, err)
	assert.Equal(t, written, now, "the settings are read and never written")

	require.NoError(t, os.WriteFile(settings, []byte("{"), 0o600))
	found, err = clouds.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, found, "settings that cannot be read have no row")
}

// The command that signs in to the cloud is the owner's: neither what the
// page reads, nor a switch, nor the app's own renewal runs it.
func TestCloud_TheSignInCommandRunsOnTheOwnersPressAlone(t *testing.T) {
	home := t.TempDir()
	signed := filepath.Join(home, "signed-in")
	settings := filepath.Join(home, ".claude", "settings.json")
	require.NoError(t, os.Mkdir(filepath.Dir(settings), 0o700))
	require.NoError(t, os.WriteFile(settings, []byte(`{"awsAuthRefresh": "touch `+signed+`", "env": {"CLAUDE_CODE_USE_BEDROCK": "1",
		"AWS_REGION": "eu-west-1", "AWS_BEARER_TOKEN_BEDROCK": "made-up", "ANTHROPIC_MODEL": "eu.anthropic.claude-sonnet-5-6"}}`), 0o600))
	keys := cloudkey.New(func() (string, error) { return home, nil }, time.Now)
	s := beginWith(t, func(parts *app.HubParts) {
		parts.Cloud = app.CloudOf(func() (string, error) { return home, nil }, keys)
	})
	daemon := &olderDaemon{clouds: place.ErrDaemonOlder}
	clouds := app.NewCloudService(s.hub.Secrets, s.hub.Participants, keys, daemon)
	bedrock := app.CloudAccount{ID: "bedrock", Where: "eu-west-1", Refresh: true}

	found, err := clouds.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{bedrock}, found, "a daemon that knows only the models of a key is too old")
	_, err = clouds.Use(t.Context())
	require.ErrorIs(t, err, place.ErrDaemonOlder)
	daemon.clouds = nil
	found, err = clouds.Use(t.Context())
	require.NoError(t, err)
	bedrock.InUse, bedrock.CanUse = true, true
	assert.Equal(t, []app.CloudAccount{bedrock}, found)
	ctx, cancel := context.WithCancel(t.Context())
	ticks := make(chan time.Time)
	followed := make(chan struct{})
	go func() {
		defer close(followed)
		app.FollowCloud(ctx, s.hub.Secrets, keys, ticks)
	}()
	ticks <- time.Now()
	ticks <- time.Now()
	cancel()
	<-followed
	assert.NoFileExists(t, signed)

	_, err = clouds.SignIn(t.Context())
	require.NoError(t, err)
	assert.FileExists(t, signed)
}

// A profile the settings change to is another account: no bot moves to it,
// and none works, until the owner says so. A sign-in the app does not take
// is said and passed over for no other.
func TestCloud_AnotherProfileWaitsForTheOwnersPress(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o700))
	write := func(env string) {
		content := `{"env": {"CLAUDE_CODE_USE_BEDROCK": "1", "AWS_REGION": "cn-north-1", "ANTHROPIC_MODEL": "our-sonnet", ` + env + `}}`
		require.NoError(t, os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(content), 0o600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(home, ".aws"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".aws", "credentials"), []byte(
		"[one]\naws_access_key_id = made-up\naws_secret_access_key = made-up\n"+
			"[two]\naws_access_key_id = made-up-too\naws_secret_access_key = made-up-too\n"), 0o600))
	write(`"AWS_PROFILE": "one"`)
	keys := cloudkey.New(func() (string, error) { return home, nil }, time.Now)
	s := beginWith(t, func(parts *app.HubParts) {
		parts.Cloud = app.CloudOf(func() (string, error) { return home, nil }, keys)
	})
	clouds := app.NewCloudService(s.hub.Secrets, s.hub.Participants, keys, &olderDaemon{})
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "ann"})
	require.NoError(t, err)
	sites := func() []string {
		kept, err := s.hub.Secrets.List(t.Context())
		require.NoError(t, err)
		var all []string
		for _, k := range kept {
			all = append(all, k.Account+"@"+strings.Join(k.Sites, ","))
		}
		return all
	}
	one := app.CloudAccount{ID: "bedrock", Where: "one · cn-north-1", InUse: true, CanUse: true}

	found, err := clouds.Use(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{one}, found)
	assert.Equal(t, []string{"one@bedrock-runtime.cn-north-1.amazonaws.com.cn"}, sites())

	write(`"AWS_PROFILE": "two"`)
	found, err = clouds.List(t.Context())
	require.NoError(t, err)
	moved := one
	moved.Gone, moved.Next = true, "two · cn-north-1"
	assert.Equal(t, []app.CloudAccount{moved}, found)
	assert.Equal(t, []string{"one@bedrock-runtime.cn-north-1.amazonaws.com.cn"}, sites())

	write(`"AWS_PROFILE": "two", "AWS_ACCESS_KEY_ID": "made-up"`)
	found, err = clouds.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "bedrock", Where: "one · cn-north-1", InUse: true,
		Unusable: "sign_in", Setting: "AWS_ACCESS_KEY_ID"}}, found)
	_, err = clouds.Use(t.Context())
	require.Error(t, err)

	write(`"AWS_PROFILE": "two"`)
	found, err = clouds.Use(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "two · cn-north-1", found[0].Where)
	assert.Empty(t, found[0].Next)
	assert.Equal(t, []string{"two@bedrock-runtime.cn-north-1.amazonaws.com.cn"}, sites())

	_, err = clouds.Leave(t.Context())
	require.NoError(t, err)
	now, err := keys.Read()
	require.NoError(t, err)
	assert.Empty(t, now.Key, "the key is dropped with the cloud")
}
