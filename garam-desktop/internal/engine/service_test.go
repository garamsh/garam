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
	companies := map[string]string{}
	for _, e := range got {
		companies[e.ID] = e.Company
	}
	assert.Equal(t, map[string]string{
		"claude-code": "Anthropic", "codex": "OpenAI", "opencode": "", "antigravity": "Google", "pi": "",
	}, companies, "an engine that runs any company's models names none")
	assert.Equal(t, engine.SignIn{Kind: engine.SignInPlace}, got[0].SignIn,
		"Claude Code signs in through the daemon")
	assert.Equal(t, engine.SignIn{Kind: engine.SignInCommand, Command: "codex login"}, got[1].SignIn)
	assert.Equal(t, engine.SignIn{Kind: engine.SignInKey}, got[2].SignIn, "opencode is given no login (bot ADR 0138)")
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

func TestHasModel_AcceptsNoneAndTheEnginesOwnAndRefusesTheRest(t *testing.T) {
	claude, err := engine.Lookup("claude-code")
	require.NoError(t, err)
	codex, err := engine.Lookup("codex")
	require.NoError(t, err)

	assert.True(t, claude.HasModel(""), "none is the engine's own")
	assert.True(t, claude.HasModel("claude-opus-5-5"))
	assert.False(t, claude.HasModel("gpt-9"))
	assert.True(t, codex.HasModel(""))
	assert.False(t, codex.HasModel("claude-opus-5-5"), "an engine that lists none offers none")
	opencode, err := engine.Lookup("opencode")
	require.NoError(t, err)
	assert.True(t, opencode.HasModel("anthropic/claude-opus-5-5"))
	assert.True(t, opencode.HasModel("openai/gpt-9"), "a key of a provider says which of its models it allows")
	assert.False(t, opencode.HasModel("openai/"))
	assert.False(t, opencode.HasModel("claude-opus-5-5"), "a model names its provider")
	assert.False(t, opencode.HasModel("mistral/large"), "no key is given for the provider")
	assert.False(t, claude.HasModel("openai/gpt-9"))
	assert.NotEmpty(t, claude.Models)
	assert.NotNil(t, codex.Models, "the list is never null for the page")
}
