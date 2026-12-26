package scenario_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/cloudkey"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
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
	keys := cloudkey.New(func() (string, error) { return home, nil }, time.Now)
	s := beginWith(t, func(parts *app.HubParts) { parts.Cloud = app.CloudOf(keys) })
	clouds := app.NewCloudService(s.hub.Secrets, s.hub.Participants, keys)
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
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east"}}, found)
	assert.Empty(t, on())

	found, err = clouds.Use(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east", InUse: true}}, found)
	assert.Equal(t, []string{ann}, on())
	bob := make("bob", "claude-code")
	assert.Equal(t, []string{ann, bob}, on())
	_, err = s.hub.Participants.SetEngine(t.Context(), cody, "claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{ann, bob, cody}, on())

	found, err = clouds.Leave(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []app.CloudAccount{{ID: "foundry", Where: "team-east"}}, found)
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
