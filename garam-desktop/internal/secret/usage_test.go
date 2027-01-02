package secret_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

var noon = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// brokenStore is a store that cannot be read or written while broken.
type brokenStore struct {
	secret.UsageStore
	broken bool
}

var errStore = errors.New("the store is broken")

func (f *brokenStore) UsedOn(ctx context.Context, day string) (map[string]int64, error) {
	if f.broken {
		return nil, errStore
	}
	return f.UsageStore.UsedOn(ctx, day)
}

func (f *brokenStore) CountUsed(ctx context.Context, epoch string, through int64, used []secret.DayTokens) error {
	if f.broken {
		return errStore
	}
	return f.UsageStore.CountUsed(ctx, epoch, through, used)
}

// limited is a hub whose model key lets ann and bob use 1000 tokens a
// day, over a gateway, at now.
type limited struct {
	secret.Service
	t       *testing.T
	gateway *gateway
	ledger  *secret.Ledger
	store   *brokenStore
	keyring *keyring
	key     secret.Secret
	now     time.Time
	open    func()
	records int64
}

func newLimited(t *testing.T) *limited {
	t.Helper()
	start, k, repository := restartable(t)
	h := &limited{t: t, keyring: k, now: noon, store: &brokenStore{UsageStore: repository.(secret.UsageStore)}}
	h.open = func() {
		h.gateway, h.ledger = &gateway{held: map[string]kept{}}, secret.NewLedger(h.store)
		h.Service = start(h.gateway, secret.WithUsage(h.ledger), secret.WithClock(func() time.Time { return h.now }))
	}
	h.open()
	h.key = claude(t, h.Service, "ann", "bob")
	require.Equal(t, 1000, h.key.Limits.TokensPerDay)
	return h
}

// uses has bot use tokens of the key, half of them in, and the limits be
// held against it.
func (h *limited) uses(bot, model string, tokens int64) {
	h.t.Helper()
	h.records++
	require.NoError(h.t, h.ledger.Count(h.t.Context(), "e", h.records, []secret.UsageEvent{{Binding: secret.GatewayName(h.key.ID, bot),
		Model: model, At: h.now, Requests: 1, InputTokens: tokens / 2, OutputTokens: tokens - tokens/2}}))
	require.NoError(h.t, h.HoldLimits(h.t.Context()))
}

// has says whether the gateway puts the key in for bot.
func (h *limited) has(bot string) bool {
	k, has := h.gateway.held[secret.GatewayName(h.key.ID, bot)]
	require.True(h.t, has, "the gateway knows the key, and answers why it puts it in for no request")
	return k.paused.IsZero()
}

// dayAfter is when the day of noon ends.
var dayAfter = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

// until is when the gateway puts the key in for bot again.
func (h *limited) until(bot string) time.Time {
	return h.gateway.held[secret.GatewayName(h.key.ID, bot)].paused
}

func (h *limited) spent() map[string]bool {
	h.t.Helper()
	spent, err := h.Spent(h.t.Context())
	require.NoError(h.t, err)
	return spent
}

func TestLedger_SumsEachBindingsUsageByModel(t *testing.T) {
	_, _, repository := restartable(t)
	l := secret.NewLedger(repository.(secret.UsageStore))
	require.NoError(t, l.Count(t.Context(), "e", 7, []secret.UsageEvent{
		{Binding: "b1", Model: "claude-opus", At: noon, Requests: 2, InputTokens: 100, OutputTokens: 40, UnreadRequests: 1},
		{Binding: "b1", Model: "claude-opus", At: noon.Add(-time.Hour), Requests: 1, InputTokens: 10, OutputTokens: 4, Refused: 1, UnreadRequests: 1},
		{Binding: "b1", Model: "claude-haiku", At: noon, Requests: 5},
		{Binding: "b2", Model: "claude-opus", At: noon, Requests: 7},
		{Binding: "", Model: "claude-opus", Requests: 9},
		{Binding: "b1", Model: "", Requests: 9},
	}))
	assert.Equal(t, []secret.ModelUsage{
		{Model: "claude-haiku", Requests: 5, Since: noon},
		{Model: "claude-opus", Requests: 3, InputTokens: 110, OutputTokens: 44, Refused: 1, UnreadRequests: 2, Since: noon.Add(-time.Hour)},
	}, l.Of("b1"))
	assert.Equal(t, []secret.ModelUsage{}, l.Of("b3"), "a binding no event named has no usage")
}

// A model key lists, on each bot given it, the usage of that bot's own
// binding, and nothing where none arrived; another kind lists none.
func TestList_ShowsEachBotsModelUsageOfAModelKey(t *testing.T) {
	h := newLimited(t)
	http := github(t, h.Service, "ann")
	h.uses("ann", "claude-opus", 1000)
	require.NoError(t, h.ledger.Count(t.Context(), "e", 9, []secret.UsageEvent{{Binding: secret.GatewayName(http.ID, "ann"), Model: "m", At: noon, Requests: 99}}))

	listed, err := h.List(t.Context())
	require.NoError(t, err)
	byID := map[string]secret.Secret{}
	for _, s := range listed {
		byID[s.ID] = s
	}
	assert.Equal(t, []secret.Use{
		{Bot: "ann", Spent: true, Usage: []secret.ModelUsage{{Model: "claude-opus", Requests: 1, InputTokens: 500, OutputTokens: 500, Since: noon}}},
		{Bot: "bob", Usage: []secret.ModelUsage{}},
	}, byID[h.key.ID].Uses)
	assert.Equal(t, []secret.Use{{Bot: "ann", ForWorkers: &onForWorkers}}, byID[http.ID].Uses, "an HTTP secret carries no model usage")
}

func TestHoldLimits_PausesTheKeyOfABotThatUsedUpItsDay(t *testing.T) {
	h := newLimited(t)
	h.uses("ann", "claude-opus", 600)
	assert.True(t, h.has("ann"))
	assert.Empty(t, h.spent())

	h.uses("ann", "claude-haiku", 400)
	assert.False(t, h.has("ann"), "the models count together")
	assert.Equal(t, dayAfter, h.until("ann"))
	assert.True(t, h.has("bob"), "each bot has a day of its own")
	assert.Equal(t, map[string]bool{"ann": true}, h.spent())

	h.now = time.Date(2026, 12, 14, 23, 59, 59, 0, time.UTC)
	require.NoError(t, h.HoldLimits(t.Context()))
	assert.False(t, h.has("ann"))
	h.now = h.now.Add(time.Second)
	require.NoError(t, h.HoldLimits(t.Context()))
	assert.True(t, h.has("ann"), "the day is over")
	assert.Empty(t, h.spent())
}

func TestChange_OfALimitHoldsAgainstWhatWasUsedToday(t *testing.T) {
	h := newLimited(t)
	h.uses("ann", "claude-opus", 1000)
	require.False(t, h.has("ann"))
	for _, c := range []struct {
		tokens int
		has    bool
	}{{1001, true}, {500, false}, {0, true}} {
		_, err := h.Change(t.Context(), h.key.ID, secret.Change{Name: "Claude", AllowedModels: h.key.AllowedModels, Limits: secret.Limits{TokensPerDay: c.tokens}})
		require.NoError(t, err)
		assert.Equal(t, c.has, h.has("ann"), c.tokens)
		assert.Equal(t, !c.has, h.spent()["ann"], c.tokens)
	}
}

// An app that starts again gives its first table with the key paused.
func TestSyncGateway_HoldsALimitThatWasUsedUpBeforeTheAppStarted(t *testing.T) {
	h := newLimited(t)
	h.uses("ann", "claude-opus", 1000)
	h.open()
	require.NoError(t, h.SyncGateway(t.Context()))
	assert.True(t, h.has("bob"))
	assert.False(t, h.has("ann"))
}

// Pausing a key reads no value, so a locked keyring leaves none in.
func TestHoldLimits_WithALockedKeyringPausesTheKey(t *testing.T) {
	h := newLimited(t)
	require.True(t, h.has("ann"))
	h.keyring.locked = true
	require.NoError(t, h.ledger.Count(t.Context(), "e", 1, []secret.UsageEvent{{Binding: secret.GatewayName(h.key.ID, "ann"), Model: "m", At: h.now, InputTokens: 1000}}))

	require.ErrorIs(t, h.HoldLimits(t.Context()), secret.ErrKeyringLocked)

	assert.False(t, h.has("ann"))
	assert.Equal(t, dayAfter, h.until("ann"))
	assert.True(t, h.has("bob"))

	h.now = dayAfter
	require.ErrorIs(t, h.HoldLimits(t.Context()), secret.ErrKeyringLocked)
	assert.True(t, h.has("ann"), "the day is over")
}

// A clock that went ahead and came back has another day end.
func TestHoldLimits_FollowsTheDayOfAClockThatWasSet(t *testing.T) {
	h := newLimited(t)
	h.uses("ann", "claude-opus", 1000)
	h.now = noon.Add(24 * time.Hour)
	h.uses("ann", "claude-opus", 1000)
	require.Equal(t, dayAfter.Add(24*time.Hour), h.until("ann"))
	h.now = noon
	require.NoError(t, h.HoldLimits(t.Context()))
	assert.Equal(t, dayAfter, h.until("ann"))
}

func TestHoldLimits_KeepsTheGatewayAsItIsWhereWhatWasUsedCannotBeRead(t *testing.T) {
	h := newLimited(t)
	h.uses("ann", "claude-opus", 1000)
	h.store.broken = true

	require.ErrorIs(t, h.HoldLimits(t.Context()), errStore)
	require.NoError(t, h.FollowErrands(t.Context()))

	assert.False(t, h.has("ann"), "it was known to be spent")
	assert.True(t, h.has("bob"))
	assert.True(t, h.ledger.Unread())
}

func TestList_SaysOfAKeyWithALimitThatItsUseWasNotRead(t *testing.T) {
	h := newLimited(t)
	free, err := h.Add(t.Context(), secret.NewSecret{Name: "Free", Value: value, Kind: secret.KindModel, Provider: secret.ProviderOpenAI, AllowedModels: []string{"m"}})
	require.NoError(t, err)
	unread := func() map[string]bool {
		listed, err := h.List(t.Context())
		require.NoError(t, err)
		said := map[string]bool{}
		for _, s := range listed {
			said[s.ID] = s.Unread
		}
		return said
	}
	assert.Equal(t, map[string]bool{h.key.ID: false, free.ID: false}, unread())
	h.ledger.Read(errStore)
	assert.Equal(t, map[string]bool{h.key.ID: true, free.ID: false}, unread())
	h.ledger.Read(nil)
	assert.Equal(t, map[string]bool{h.key.ID: false, free.ID: false}, unread())
}

func TestDayLimits_NamesTheKeysOfABotThatHaveOne(t *testing.T) {
	h := newLimited(t)
	require.NoError(t, h.TakeBack(t.Context(), h.key.ID, "bob"))
	is := func(bot, want string) {
		t.Helper()
		got, err := h.DayLimits(t.Context(), bot)
		require.NoError(t, err)
		assert.Equal(t, want, got)
	}
	is("ann", h.key.ID+"=1000")
	is("bob", "")
	for limits, want := range map[secret.Limits]string{{TokensPerDay: 2000}: h.key.ID + "=2000", {}: ""} {
		_, err := h.Change(t.Context(), h.key.ID, secret.Change{Name: "Claude", Limits: limits, AllowedModels: h.key.AllowedModels})
		require.NoError(t, err)
		is("ann", want)
	}
}
