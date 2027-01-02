package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/givenwork"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// actingBots are registrations of which mira and the paused noor act in
// an organization.
type actingBots struct{ registeredbot.Service }

func (actingBots) List(context.Context) ([]registeredbot.Registration, error) {
	return []registeredbot.Registration{{Bot: "mira"}, {Bot: "noor", Paused: "elsewhere"}, {Bot: "kit"}, {}}, nil
}

func (actingBots) Acting(_ context.Context, bot string) (registeredbot.Acting, error) {
	if bot == "kit" {
		return registeredbot.Acting{}, registeredbot.ErrNotRegistered
	}
	return registeredbot.Acting{Organization: "acme", Slug: "reg-" + bot}, nil
}

func TestGivenBotsWorking_AreThoseThisPCCarriesFor(t *testing.T) {
	bots, err := givenBots{registered: actingBots{}}.Working(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []givenwork.Bot{{ID: "mira", Organization: "acme", Slug: "reg-mira"}}, bots)
}

func TestGivenBotsBasis_ChangesWithWhatTheOwnersChoiceRestsOn(t *testing.T) {
	basis := func(engine, company string, keyed bool) string {
		t.Helper()
		of, err := givenBots{
			ai: func(context.Context, string) (registeredbot.AI, error) {
				return registeredbot.AI{Engine: engine, Company: company}, nil
			},
			givenKey: func(context.Context, string) (bool, error) { return keyed, nil },
		}.Basis(t.Context(), "mira")
		require.NoError(t, err)
		return of
	}
	assert.Equal(t, basis("opencode", "openai", true), basis("opencode", "openai", true))
	seen := map[string]bool{}
	for _, of := range []string{
		basis("opencode", "openai", true), basis("codex", "openai", true),
		basis("opencode", "google", true), basis("opencode", "openai", false),
	} {
		assert.False(t, seen[of], "%q is two", of)
		seen[of] = true
	}
}

func TestGivenBotsBasis_IsNoneWhereItCannotBeRead(t *testing.T) {
	away := errors.New("away")
	for name, b := range map[string]givenBots{
		"the engine is not read":  {ai: func(context.Context, string) (registeredbot.AI, error) { return registeredbot.AI{}, away }},
		"the engine is not known": {ai: func(context.Context, string) (registeredbot.AI, error) { return registeredbot.AI{}, nil }},
		"the key is not read": {
			ai:       func(context.Context, string) (registeredbot.AI, error) { return registeredbot.AI{Engine: "codex"}, nil },
			givenKey: func(context.Context, string) (bool, error) { return false, away },
		},
	} {
		if b.givenKey == nil {
			b.givenKey = func(context.Context, string) (bool, error) { return false, nil }
		}
		_, err := b.Basis(t.Context(), "mira")
		require.Error(t, err, name)
	}
}
