package engine_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

// found is a host that holds the commands it names.
type found map[string]bool

func (f found) Find(command string) bool { return f[command] }

func TestList_AnswersTheCatalogWithWhatThisPCHolds(t *testing.T) {
	got := engine.NewService(found{"claude": true, "agy": true}).List()

	ids, installed := []string{}, map[string]bool{}
	for _, e := range got {
		ids = append(ids, e.ID)
		installed[e.ID] = e.Installed
	}
	assert.Equal(t, []string{"claude-code", "codex", "opencode", "antigravity", "pi"}, ids)
	assert.Equal(t, map[string]bool{
		"claude-code": true, "codex": false, "opencode": false, "antigravity": true, "pi": false,
	}, installed)
	assert.Equal(t, engine.SignIn{Kind: engine.SignInPlace}, got[0].SignIn,
		"Claude Code signs in through the daemon")
	assert.Equal(t, engine.SignIn{Kind: engine.SignInCommand, Command: "codex login"}, got[1].SignIn)
	assert.Equal(t, engine.Default, got[0].ID)
}

func TestList_GivesNoCallerTheCatalogToChange(t *testing.T) {
	s := engine.NewService(found{})
	s.List()[0].Hosts[0] = "elsewhere.example"

	assert.Equal(t, []string{"api.anthropic.com"}, s.List()[0].Hosts)
	e, err := engine.Lookup("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.anthropic.com"}, e.Hosts)
	assert.NotNil(t, s.List()[1].Hosts, "an engine with no hosts answers an empty list")
}

func TestLookup_RefusesAnEngineTheCatalogDoesNotHold(t *testing.T) {
	_, err := engine.Lookup("gravity")
	assert.ErrorIs(t, err, engine.ErrUnknown)
}
