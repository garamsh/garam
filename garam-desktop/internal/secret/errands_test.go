package secret_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// doing answers bots as those that do errands, which a test changes.
func doing(bots *map[string][]string) secret.Option {
	return secret.WithErrands(func(context.Context) (map[string][]string, error) { return *bots, nil })
}

// An errand's bot runs on the model keys of the bot it is of, and has
// no other secret of it: a missing key would have it run on the login.
func TestFollowErrands_GivesAnErrandsBotTheModelKeysAndNoOtherSecret(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	errands := map[string][]string{}
	secrets, _ := withGateway(t, g, doing(&errands))
	key := claude(t, secrets, "ann")
	other := github(t, secrets, "ann", "bob")
	own := []string{secret.GatewayName(key.ID, "ann"), secret.GatewayName(other.ID, "ann"), secret.GatewayName(other.ID, "bob")}
	slices.Sort(own)

	errands["ann"] = []string{"errand-1"}
	errands["bob"] = []string{"errand-2"}
	require.NoError(t, secrets.FollowErrands(t.Context()))

	copied := secret.GatewayName(key.ID, "errand-1")
	assert.ElementsMatch(t, append(slices.Clone(own), copied), slices.Collect(maps.Keys(g.held)))
	assert.Equal(t, g.held[secret.GatewayName(key.ID, "ann")], g.held[copied])
	bound, err := secrets.Bindings(t.Context())
	require.NoError(t, err)
	require.Len(t, bound["errand-1"], 1)
	assert.Equal(t, copied, bound["errand-1"][0].Gateway)
	assert.NotEqual(t, bound["ann"][0].Placeholder, bound["errand-1"][0].Placeholder)
	assert.Empty(t, bound["errand-2"])

	delete(errands, "ann")
	require.NoError(t, secrets.FollowErrands(t.Context()))
	assert.ElementsMatch(t, own, slices.Collect(maps.Keys(g.held)), "a key goes with the errand's bot")
}

func TestTakeBack_TakesTheKeyFromTheErrandsBotToo(t *testing.T) {
	for _, locked := range []bool{false, true} {
		g := &gateway{held: map[string]kept{}}
		errands := map[string][]string{"ann": {"errand-1"}, "bob": {"errand-2"}}
		secrets, k := withGateway(t, g, doing(&errands))
		key := claude(t, secrets, "ann", "bob")
		require.Len(t, g.held, 4)
		k.locked = locked

		require.NoError(t, secrets.TakeBack(t.Context(), key.ID, "ann"))
		assert.ElementsMatch(t, []string{secret.GatewayName(key.ID, "bob"), secret.GatewayName(key.ID, "errand-2")},
			slices.Collect(maps.Keys(g.held)), "locked: %v", locked)
	}
}

func TestSyncGateway_ChangesNothingWhereTheErrandsBotsAreNotKnown(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	var fails error
	secrets, _ := withGateway(t, g, secret.WithErrands(func(context.Context) (map[string][]string, error) {
		return map[string][]string{"ann": {"errand-1"}}, fails
	}))
	claude(t, secrets, "ann")
	require.Len(t, g.held, 2)
	fails = errors.New("the database is gone")
	require.ErrorIs(t, secrets.FollowErrands(t.Context()), fails)
	assert.Len(t, g.held, 2)
}

func TestList_CountsWhatAnErrandUsedAsItsBots(t *testing.T) {
	ledger := secret.NewLedger()
	errands := map[string][]string{"ann": {"errand-1"}}
	secrets, _ := withGateway(t, &gateway{held: map[string]kept{}}, secret.WithUsage(ledger), doing(&errands))
	key := claude(t, secrets, "ann")
	ledger.Add(
		secret.UsageEvent{Binding: secret.GatewayName(key.ID, "ann"), Model: "claude-opus", At: noon, Requests: 3, InputTokens: 30},
		secret.UsageEvent{Binding: secret.GatewayName(key.ID, "errand-1"), Model: "claude-opus", At: noon, Requests: 2, InputTokens: 5},
	)
	listed, err := secrets.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, []secret.ModelUsage{{Model: "claude-opus", Requests: 5, InputTokens: 35, Since: noon}}, listed[0].Uses[0].Usage)
}
