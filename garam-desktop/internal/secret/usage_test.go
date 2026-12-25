package secret_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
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
	require.NoError(t, secrets.Give(t.Context(), key.ID, "ann"))
	require.NoError(t, secrets.Give(t.Context(), key.ID, "bob"))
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

// A bot has used up its day once its own binding reached the limit of
// tokens a day, until the day is over or the key is given another limit.
func TestSpent_IsABotThatUsedUpTheTokensOfItsDay(t *testing.T) {
	assert.Equal(t, connection.LimitTokensPerDay, secret.LimitTokensPerDay)
	ledger := secret.NewLedger()
	now := noon
	secrets, _ := withGateway(t, &gateway{held: map[string]kept{}}, secret.WithUsage(ledger), secret.WithClock(func() time.Time { return now }))
	key, err := secrets.Add(t.Context(), secret.NewSecret{
		Name: "Claude key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-opus-5-5"},
		Limits: secret.Limits{TokensPerDay: 1000},
	})
	require.NoError(t, err)
	for _, bot := range []string{"ann", "bob"} {
		require.NoError(t, secrets.Give(t.Context(), key.ID, bot))
	}
	is := func(want map[string]bool) {
		t.Helper()
		got, err := secrets.Spent(t.Context())
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	reached := func(limit string) {
		ledger.Add(secret.UsageEvent{Binding: secret.GatewayName(key.ID, "ann"), Model: "claude-opus", At: now, Reached: true, Limit: limit})
	}
	is(map[string]bool{})
	reached(connection.LimitRequestsPerMinute)
	is(map[string]bool{})
	reached(connection.LimitTokensPerDay)
	is(map[string]bool{"ann": true})

	before := now
	now = now.Add(24 * time.Hour)
	is(map[string]bool{})
	now = before
	is(map[string]bool{"ann": true})
	_, err = secrets.Change(t.Context(), key.ID, secret.Change{Name: "Claude key", Limits: secret.Limits{TokensPerDay: 2000}, AllowedModels: []string{"claude-opus-5-5"}})
	require.NoError(t, err)
	is(map[string]bool{})
	reached(connection.LimitTokensPerDay)
	is(map[string]bool{})
	now = now.Add(time.Second)
	reached(connection.LimitTokensPerDay)
	is(map[string]bool{"ann": true})
}

// What a bot used is counted anew once the app starts again, and what
// its owner lets it use is as it was until they change it.
func TestDayLimits_StayAsTheyAreWhereTheCountBeginsAnew(t *testing.T) {
	open, _, _ := restartable(t)
	ledger := secret.NewLedger()
	secrets := open(&gateway{held: map[string]kept{}}, secret.WithUsage(ledger))
	key, err := secrets.Add(t.Context(), secret.NewSecret{
		Name: "Claude key", Value: value, Kind: secret.KindModel, Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-opus-5-5"},
		Limits: secret.Limits{TokensPerDay: 1000},
	})
	require.NoError(t, err)
	require.NoError(t, secrets.Give(t.Context(), key.ID, "ann"))
	is := func(bot, want string) {
		t.Helper()
		got, err := secrets.DayLimits(t.Context(), bot)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	ledger.Add(secret.UsageEvent{Binding: secret.GatewayName(key.ID, "ann"), Model: "claude-opus", At: time.Now(), Reached: true, Limit: connection.LimitTokensPerDay})
	spent, err := secrets.Spent(t.Context())
	require.NoError(t, err)
	require.True(t, spent["ann"])
	is("ann", key.ID+"=1000")
	is("bob", "")

	secrets = open(&gateway{held: map[string]kept{}}, secret.WithUsage(secret.NewLedger()))
	spent, err = secrets.Spent(t.Context())
	require.NoError(t, err)
	assert.False(t, spent["ann"])
	is("ann", key.ID+"=1000")

	for limits, want := range map[secret.Limits]string{
		{TokensPerDay: 1000, RequestsPerMinute: 5}: key.ID + "=1000", {TokensPerDay: 2000}: key.ID + "=2000", {}: "",
	} {
		_, err = secrets.Change(t.Context(), key.ID, secret.Change{Name: "Claude key", Limits: limits, AllowedModels: []string{"claude-opus-5-5"}})
		require.NoError(t, err)
		is("ann", want)
	}
}
