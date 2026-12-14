package secret_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

var noon = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// The ledger sums each binding's usage by model, keeps the oldest time
// counted and the last limit reached, and skips an event naming no
// binding or no model.
func TestLedger_SumsEachBindingsUsageByModel(t *testing.T) {
	l := secret.NewLedger()
	l.Add(
		secret.UsageEvent{Binding: "b1", Model: "claude-opus", At: noon, Requests: 2, InputTokens: 100, OutputTokens: 40},
		secret.UsageEvent{Binding: "b1", Model: "claude-opus", At: noon.Add(-time.Hour), Requests: 1, InputTokens: 10, OutputTokens: 4, Refused: 1},
		secret.UsageEvent{Binding: "b1", Model: "claude-haiku", At: noon, Requests: 5},
		secret.UsageEvent{Binding: "b2", Model: "claude-opus", At: noon, Requests: 7},
		secret.UsageEvent{Binding: "b1", Model: "claude-opus", At: noon.Add(time.Minute), Reached: true, Limit: "tokensPerDay"},
		secret.UsageEvent{Binding: "", Model: "claude-opus", Requests: 9},
		secret.UsageEvent{Binding: "b1", Model: "", Requests: 9},
	)
	limitAt := noon.Add(time.Minute)
	assert.Equal(t, []secret.ModelUsage{
		{Model: "claude-haiku", Requests: 5, Since: noon},
		{
			Model: "claude-opus", Requests: 3, InputTokens: 110, OutputTokens: 44, Refused: 1,
			Since: noon.Add(-time.Hour), Limit: "tokensPerDay", LimitAt: &limitAt,
		},
	}, l.Of("b1"))
	assert.Equal(t, []secret.ModelUsage{}, l.Of("b3"), "a binding no event named has no usage")

	l.Reset()
	assert.Equal(t, []secret.ModelUsage{}, l.Of("b1"), "a reset forgets every count")
}

// A model key lists, on each bot given it, the usage of that bot's own
// binding, and nothing where none arrived; another kind lists none.
func TestList_ShowsEachBotsModelUsageOfAModelKey(t *testing.T) {
	ledger := secret.NewLedger()
	secrets, _ := withGateway(t, &gateway{held: map[string]kept{}}, secret.WithUsage(ledger))
	key, err := secrets.Add(t.Context(), secret.NewSecret{
		Name: "Claude key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-opus-5-5"},
	})
	require.NoError(t, err)
	require.NoError(t, secrets.Give(t.Context(), key.ID, "ann", ""))
	require.NoError(t, secrets.Give(t.Context(), key.ID, "bob", ""))
	http := github(t, secrets, "ann")
	ledger.Add(
		secret.UsageEvent{Binding: secret.GatewayName(key.ID, "ann"), Model: "claude-opus", At: noon, Requests: 3, InputTokens: 30, OutputTokens: 12},
		secret.UsageEvent{Binding: secret.GatewayName(http.ID, "ann"), Model: "claude-opus", At: noon, Requests: 99},
	)

	listed, err := secrets.List(t.Context())
	require.NoError(t, err)
	byID := map[string]secret.Secret{}
	for _, s := range listed {
		byID[s.ID] = s
	}
	require.Len(t, byID[key.ID].Uses, 2)
	assert.Equal(t, []secret.ModelUsage{{Model: "claude-opus", Requests: 3, InputTokens: 30, OutputTokens: 12, Since: noon}},
		byID[key.ID].Uses[0].Usage, "ann's binding")
	assert.Equal(t, []secret.ModelUsage{}, byID[key.ID].Uses[1].Usage, "bob's binding reported nothing")
	assert.Nil(t, byID[http.ID].Uses[0].Usage, "an HTTP secret carries no model usage")
}
