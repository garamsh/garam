package engine_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/engineprograms"
	"github.com/garamsh/garam/garam-desktop/internal/engine"
)

// found is a host that holds the commands it names.
type found map[string]bool

func (f found) Find(command string) bool { return f[command] }

func (f found) Missing(harness string) ([]string, bool) {
	var missing []string
	for _, name := range engineprograms.Of(harness) {
		if !f[name] {
			missing = append(missing, name)
		}
	}
	return missing, len(engineprograms.Of(harness)) > 0
}

// Advice says to install what is Elsewhere.
func (f found) Advice(names []string) engine.Advice {
	if f.Elsewhere(names) {
		return engine.AdviceInstall
	}
	return engine.AdviceNone
}

// Elsewhere holds the programs named with a ~ in the person's folders.
func (f found) Elsewhere(names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return f["~"+name] })
}

// says is an opencode that answers for its models what it returns.
type says func(ctx context.Context) ([]string, error)

func (s says) List(ctx context.Context) ([]string, error) { return s(ctx) }

func unasked(t *testing.T) says {
	return func(context.Context) ([]string, error) {
		t.Error("an opencode the PC does not hold was asked")
		return nil, nil
	}
}

// keyless is the models s lists for opencode with no key, and whether
// opencode said so.
func keyless(t *testing.T, s engine.Service) (ids []string, known bool) {
	t.Helper()
	for _, e := range listed(t, s) {
		if e.ID != "opencode" {
			assert.False(t, e.KeylessKnown)
			continue
		}
		for _, m := range e.Models {
			assert.True(t, e.HasModel(m.ID), m.ID)
			if name, ok := strings.CutPrefix(m.ID, "opencode/"); ok {
				assert.Equal(t, name, m.Name)
				ids = append(ids, m.ID)
			}
		}
		assert.Greater(t, len(e.Models), len(ids), "the models a key is given for stay")
		known = e.KeylessKnown
	}
	return ids, known
}

func TestList_HoldsTheModelsOpencodeSaysNeedNoKeyAndAsksItAgainInAnHour(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		answer, failure, asked := []string{"opencode/one-free", "opencode/two-free"}, error(nil), 0
		s := engine.NewService(found{"opencode": true}, says(func(context.Context) ([]string, error) {
			asked++
			return answer, failure
		}))

		ids, known := keyless(t, s)
		assert.Equal(t, []string{"opencode/one-free", "opencode/two-free"}, ids)
		assert.True(t, known)
		answer = []string{"opencode/three-free"}
		ids, _ = keyless(t, s)
		assert.Equal(t, []string{"opencode/one-free", "opencode/two-free"}, ids)
		assert.Equal(t, 1, asked)

		time.Sleep(61 * time.Minute)
		keyless(t, s)
		synctest.Wait()
		ids, _ = keyless(t, s)
		assert.Equal(t, []string{"opencode/three-free"}, ids)

		failure = errors.New("no network")
		time.Sleep(61 * time.Minute)
		keyless(t, s)
		synctest.Wait()
		ids, known = keyless(t, s)
		assert.Equal(t, []string{"opencode/three-free"}, ids, "what it last said stays")
		assert.True(t, known)
		assert.Equal(t, 3, asked)
	})
}

func TestList_HoldsTheOneOpencodeAlwaysHasUntilItSaysMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := engine.NewService(found{"opencode": true}, says(func(context.Context) ([]string, error) {
			time.Sleep(10 * time.Second)
			return []string{"opencode/one-free"}, nil
		}))

		began := time.Now()
		ids, known := keyless(t, s)
		assert.Equal(t, []string{"opencode/big-pickle"}, ids)
		assert.False(t, known)
		assert.Equal(t, 3*time.Second, time.Since(began), "a page waits no longer")

		time.Sleep(10 * time.Second)
		ids, known = keyless(t, s)
		assert.Equal(t, []string{"opencode/one-free"}, ids)
		assert.True(t, known)
	})
}

func TestList_AnswersTheCatalogWithWhatThisPCHolds(t *testing.T) {
	got := listed(t, engine.NewService(found{"claude": true, "agy": true}, unasked(t)))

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

// A bot of Codex needs the command its sign-in runs and its adapter's.
func TestList_SaysWhichProgramsABotOfAnEngineDoesNotFind(t *testing.T) {
	codex := func(host found) engine.Engine { return listed(t, engine.NewService(host, unasked(t)))[1] }

	got := codex(found{"codex": true})
	assert.False(t, got.Installed, "the sign-in alone would run")
	assert.Equal(t, []string{"codex-acp"}, got.Missing)
	assert.False(t, got.Elsewhere)

	got = codex(found{"~codex": true})
	assert.Equal(t, []string{"codex", "codex-acp"}, got.Missing)
	assert.True(t, got.Elsewhere)

	got = codex(found{"codex": true, "codex-acp": true})
	assert.True(t, got.Installed)
	assert.Empty(t, got.Missing)
	assert.NotNil(t, got.Missing, "the list is never null for the page")
}

func TestList_GivesNoCallerTheCatalogToChange(t *testing.T) {
	s := engine.NewService(found{}, unasked(t))
	listed(t, s)[0].Hosts[0] = "elsewhere.example"

	assert.Equal(t, []string{"api.anthropic.com"}, listed(t, s)[0].Hosts)
	e, err := engine.Lookup("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{"api.anthropic.com"}, e.Hosts)
	assert.NotNil(t, listed(t, s)[1].Hosts, "an engine with no hosts answers an empty list")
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
	assert.True(t, opencode.HasModel("opencode/big-pickle"), "a free model needs no key")
	assert.False(t, opencode.HasModel("opencode/"))
	assert.False(t, opencode.HasModel("ollama/llama"), "a bot reaches no port of the PC")
	assert.False(t, claude.HasModel("opencode/big-pickle"))
	assert.False(t, opencode.HasModel("openai/"))
	assert.False(t, opencode.HasModel("claude-opus-5-5"), "a model names its provider")
	assert.False(t, opencode.HasModel("mistral/large"), "no key is given for the provider")
	assert.False(t, claude.HasModel("openai/gpt-9"))
	assert.NotEmpty(t, claude.Models)
	assert.NotNil(t, codex.Models, "the list is never null for the page")
}

func listed(t *testing.T, s engine.Service) []engine.Engine {
	t.Helper()
	all, err := s.List(t.Context())
	require.NoError(t, err)
	return all
}
