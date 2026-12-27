package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

type onClaude struct{ participant.Service }

func (onClaude) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Kind: participant.KindBot}, nil
}

// keyList are model keys that every bot was given.
type keyList struct {
	secret.Repository
	keys []secret.Secret
}

func (k keyList) List(context.Context) ([]secret.Secret, error) { return k.keys, nil }

// A bot given a key of its own runs on that alone, so a cloud's models say
// nothing of it.
func TestEnginesKey_ABotsOwnKeyComesBeforeACloudsInWhateverOrder(t *testing.T) {
	cloud := secret.Secret{ID: "claude-code-cloud", Kind: secret.KindModel, Provider: secret.ProviderFoundry, AllowedModels: []string{"our-opus"}}
	own := func(id string, models ...string) secret.Secret {
		return secret.Secret{ID: id, Kind: secret.KindModel, Provider: secret.ProviderAnthropic, AllowedModels: models}
	}
	for name, c := range map[string]struct {
		keys    []secret.Secret
		allowed secret.Provider
	}{
		"the cloud's alone":        {keys: []secret.Secret{cloud}, allowed: secret.ProviderAnthropic},
		"one of no model after it": {keys: []secret.Secret{cloud, own("own")}},
		"one of no model before":   {keys: []secret.Secret{own("a"), cloud}},
		"one of a model":           {keys: []secret.Secret{cloud, own("own", "m")}, allowed: secret.ProviderAnthropic},
	} {
		t.Run(name, func(t *testing.T) {
			e := engines{participants: onClaude{}, keys: keyList{keys: c.keys}, grants: grantedToMira{}}

			given, allowed, err := e.key(t.Context(), "mira")

			require.NoError(t, err)
			assert.True(t, given)
			assert.Equal(t, c.allowed, allowed)
		})
	}
}
