package scenario_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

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
	s := beginWith(t, func(parts *app.HubParts) {
		parts.Foundry = app.FoundryOf(func() (string, error) { return home, nil })
	})
	var older error
	clouds := app.NewCloudService(s.hub.Secrets, s.hub.Participants, func(context.Context) error { return older },
		func() (string, error) { return home, nil })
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
	assert.Equal(t, []app.CloudAccount{{ID: app.CloudFoundry, Where: "team-east", CanUse: true}}, found)
	assert.Empty(t, on())

	older = place.ErrDaemonOlder
	_, err = clouds.Use(t.Context())
	require.ErrorIs(t, err, place.ErrDaemonOlder)
	assert.Empty(t, on())
	found, err = clouds.List(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: app.CloudFoundry, Where: "team-east"}}, found)
	older = nil

	found, err = clouds.Use(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: app.CloudFoundry, Where: "team-east", InUse: true, CanUse: true}}, found)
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
	assert.Equal(t, []app.CloudAccount{{ID: app.CloudFoundry, Where: "team-east", CanUse: true}}, found)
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

// A bot cannot run on Bedrock or Vertex AI yet. The owner whose Claude Code
// does is told so, and nothing is offered or given to a bot by itself.
func TestCloud_TellsOfOneNoBotCanRunOnYet(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(home, ".claude"), 0o700))
	s := beginWith(t, func(parts *app.HubParts) {
		parts.Foundry = app.FoundryOf(func() (string, error) { return home, nil })
	})
	clouds := app.NewCloudService(s.hub.Secrets, s.hub.Participants, func(context.Context) error { return nil },
		func() (string, error) { return home, nil })
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "ann"})
	require.NoError(t, err)

	for content, want := range map[string][]string{
		`{"env": {"CLAUDE_CODE_USE_BEDROCK": "1", "AWS_REGION": "eu-west-1", "ANTHROPIC_MODEL": "m"}}`: {"bedrock"},
		`{"env": {"CLAUDE_CODE_USE_VERTEX": "true"}}`:                                                  {"vertex"},
		`{"env": {"CLAUDE_CODE_USE_VERTEX": "0"}}`:                                                     nil,
		`{`: {},
	} {
		require.NoError(t, os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(content), 0o600))
		coming, err := clouds.Coming(t.Context())
		require.NoError(t, err)
		assert.Equal(t, want, coming, content)
		listed, err := clouds.List(t.Context())
		require.NoError(t, err)
		assert.Empty(t, listed)
		_, err = clouds.Use(t.Context())
		require.Error(t, err)
		kept, err := s.hub.Secrets.List(t.Context())
		require.NoError(t, err)
		assert.Empty(t, kept)
	}
}
