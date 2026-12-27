package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// onEngine is a bot on harness, and records the models it is set to.
type onEngine struct {
	participant.Service
	harness string
	set     *[]string
}

func (o onEngine) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Kind: participant.KindBot, Harness: o.harness}, nil
}

func (o onEngine) SetModel(_ context.Context, id, model string) (participant.Participant, error) {
	*o.set = append(*o.set, model)
	return participant.Participant{ID: id}, nil
}

func (k keyList) Get(_ context.Context, id string) (secret.Secret, error) {
	for _, each := range k.keys {
		if each.ID == id {
			return each, nil
		}
	}
	return secret.Secret{}, secret.ErrNotFound
}

type gives struct{ secret.Service }

func (gives) GiveWhole(context.Context, string, string) error { return nil }

func modelKeyOf(provider secret.Provider, models ...string) secret.Secret {
	return secret.Secret{ID: "key", Kind: secret.KindModel, Provider: provider, AllowedModels: models}
}

func on(harness, model string, keys ...secret.Secret) (engines, *[]string) {
	set := &[]string{}
	return engines{
		participants: onEngine{harness: harness, set: set},
		keys:         keyList{keys: keys},
		grants:       grantedToMira{},
		model:        func(context.Context, string) (string, error) { return model, nil },
	}, set
}

func TestEnginesLacksModel(t *testing.T) {
	anthropic := modelKeyOf(secret.ProviderAnthropic, "claude-haiku-5-5")
	for name, c := range map[string]struct {
		harness, model string
		keys           []secret.Secret
		lacks          bool
	}{
		"a model the key allows":    {model: "claude-haiku-5-5", keys: []secret.Secret{anthropic}},
		"another model":             {model: "claude-opus-5-6", keys: []secret.Secret{anthropic}, lacks: true},
		"no model":                  {keys: []secret.Secret{anthropic}, lacks: true},
		"no key":                    {model: "claude-opus-5-6"},
		"a cloud's key alone":       {model: "claude-opus-5-6", keys: []secret.Secret{modelKeyOf(secret.ProviderFoundry, "ours")}},
		"a key of another company":  {model: "claude-opus-5-6", keys: []secret.Secret{modelKeyOf(secret.ProviderOpenAI, "gpt-6")}},
		"codex with no model":       {harness: "codex", keys: []secret.Secret{modelKeyOf(secret.ProviderOpenAI, "gpt-6")}, lacks: true},
		"opencode's named provider": {harness: "opencode", model: "anthropic/claude-haiku-5-5", keys: []secret.Secret{anthropic}},
		"opencode on another":       {harness: "opencode", model: "anthropic/claude-opus-5-6", keys: []secret.Secret{anthropic}, lacks: true},
		"opencode on a free model":  {harness: "opencode", model: "opencode/big-pickle", keys: []secret.Secret{anthropic}},
	} {
		t.Run(name, func(t *testing.T) {
			e, _ := on(c.harness, c.model, c.keys...)

			lacks, err := e.LacksModel(t.Context(), "mira")

			require.NoError(t, err)
			assert.Equal(t, c.lacks, lacks)
		})
	}
}

// A key that allows one model leaves no choice to ask for.
func TestGive_AKeyOfOneModelPutsTheBotOnIt(t *testing.T) {
	for name, c := range map[string]struct {
		harness, model string
		key            secret.Secret
		set            []string
	}{
		"one model":         {model: "claude-opus-5-6", key: modelKeyOf(secret.ProviderAnthropic, "claude-haiku-5-5"), set: []string{"claude-haiku-5-5"}},
		"opencode":          {harness: "opencode", key: modelKeyOf(secret.ProviderOpenAI, "gpt-6"), set: []string{"openai/gpt-6"}},
		"already on it":     {model: "claude-haiku-5-5", key: modelKeyOf(secret.ProviderAnthropic, "claude-haiku-5-5"), set: []string{}},
		"several models":    {key: modelKeyOf(secret.ProviderAnthropic, "a", "b"), set: []string{}},
		"a cloud's key":     {key: modelKeyOf(secret.ProviderFoundry, "ours"), set: []string{}},
		"not its company's": {key: modelKeyOf(secret.ProviderOpenAI, "gpt-6"), set: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			e, set := on(c.harness, c.model, c.key)

			require.NoError(t, fittedSecrets{Service: gives{}, runs: e}.GiveWhole(t.Context(), "key", "mira"))

			assert.Equal(t, c.set, *set)
		})
	}
}
