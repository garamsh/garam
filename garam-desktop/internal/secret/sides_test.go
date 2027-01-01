package secret_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// workers is the secret.Sides a test sets the turns in hand of.
type workers struct {
	inHand []secret.SideUse
	fails  error
}

func (w *workers) InHand(context.Context) ([]secret.SideUse, error) { return w.inHand, w.fails }

// lending is a hub whose secret GitHub the bot ann is given, and picked
// for ann's worker w1, which has a turn in hand.
func lending(t *testing.T, opts ...secret.Option) (secret.Service, *gateway, *keyring, *workers, secret.Secret) {
	t.Helper()
	g := &gateway{held: map[string]kept{}}
	w := &workers{}
	secrets, k := withGateway(t, g, append(opts, secret.WithSides(w))...)
	added := github(t, secrets, "ann")
	w.inHand = []secret.SideUse{{Side: "w1", Bot: "ann", Secrets: []string{added.ID}}}
	require.NoError(t, secrets.FollowSides(t.Context()))
	require.Contains(t, g.held, secret.GatewayName(added.ID, "w1"), "the control: it is lent")
	return secrets, g, k, w, added
}

func TestFollowSides_LendsAWorkerNothingUnlessAllFourHold(t *testing.T) {
	for name, without := range map[string]func(*testing.T, secret.Service, *workers, secret.Secret){
		"its bot is given it": func(t *testing.T, s secret.Service, w *workers, k secret.Secret) {
			w.inHand[0].Bot = "bob"
		},
		"it was picked": func(_ *testing.T, _ secret.Service, w *workers, _ secret.Secret) {
			w.inHand[0].Secrets = nil
		},
		"the switch is on": func(t *testing.T, s secret.Service, _ *workers, k secret.Secret) {
			require.NoError(t, s.SetForWorkers(t.Context(), k.ID, "ann", false))
		},
		"a turn of it is in hand": func(_ *testing.T, _ secret.Service, w *workers, _ secret.Secret) {
			w.inHand = nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			secrets, g, _, w, added := lending(t)
			without(t, secrets, w, added)
			require.NoError(t, secrets.FollowSides(t.Context()))
			assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
			assert.Contains(t, g.held, secret.GatewayName(added.ID, "ann"), "its bot keeps its own")
		})
	}
}

// A worker's stand-in and copy are its own, so neither its bot's nor its
// own is swapped in the other's sandbox.
func TestBindings_GiveAWorkerAStandInOfItsOwn(t *testing.T) {
	secrets, _, _, _, added := lending(t)
	bound, err := secrets.Bindings(t.Context())
	require.NoError(t, err)
	require.Len(t, bound["ann"], 1)
	require.Len(t, bound["w1"], 1)
	assert.Equal(t, secret.StandIn(added.ID, "w1"), bound["w1"][0].Placeholder)
	assert.NotEqual(t, bound["ann"][0].Placeholder, bound["w1"][0].Placeholder)
	assert.NotEqual(t, bound["ann"][0].Gateway, bound["w1"][0].Gateway)
}

// The gateway's copy goes as the turn ends, though the keyring is locked
// and no value can be read.
func TestFollowSides_TakesTheCopyWhenTheTurnEnds(t *testing.T) {
	secrets, g, k, w, added := lending(t)
	w.inHand = nil
	k.locked = true
	require.ErrorIs(t, secrets.FollowSides(t.Context()), secret.ErrKeyringLocked)
	assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "ann"))
}

func TestFollowSides_LeavesNoWorkerACopyWhereTheTurnsCannotBeTold(t *testing.T) {
	secrets, g, _, w, added := lending(t)
	w.fails = errors.New("the database is gone")
	require.ErrorIs(t, secrets.FollowSides(t.Context()), w.fails)
	assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
}

// What its bot loses during a turn, the worker loses at once: no turn
// end or other sync is waited for.
func TestTakeBack_TakesAWorkersCopyAtOnce(t *testing.T) {
	secrets, g, _, _, added := lending(t)
	require.NoError(t, secrets.TakeBack(t.Context(), added.ID, "ann"))
	assert.Empty(t, g.held)
}

func TestSetForWorkers_AppliesToATurnInHand(t *testing.T) {
	secrets, g, _, _, added := lending(t)
	require.NoError(t, secrets.SetForWorkers(t.Context(), added.ID, "ann", false))
	assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
	require.NoError(t, secrets.SetForWorkers(t.Context(), added.ID, "ann", true))
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "w1"))
}

// The permission check is asked of the worker's bot, and what it denies
// the bot the worker does not have.
func TestSyncGateway_LendsAWorkerNothingItsBotIsNotAllowed(t *testing.T) {
	allowed := true
	secrets, g, _, _, added := lending(t, secret.WithCheck(func(_ context.Context, bot, _ string) (bool, time.Time, error) {
		return allowed && bot == "ann", time.Time{}, nil
	}))
	require.NoError(t, secrets.SyncGateway(t.Context()))
	require.Contains(t, g.held, secret.GatewayName(added.ID, "w1"))
	allowed = false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Empty(t, g.held)
}

// A worker reaches its bot's model by its bot's socket, and has no copy
// of the key though its record named it.
func TestFollowSides_LendsNoModelKeyAndLinksTheWorkerToItsBots(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	w := &workers{}
	secrets, _ := withGateway(t, g, secret.WithSides(w),
		secret.WithErrands(func(context.Context) (map[string][]string, error) {
			return map[string][]string{"ann": {"errand-1"}}, nil
		}))
	key := claude(t, secrets, "ann")
	w.inHand = []secret.SideUse{{Side: "w1", Bot: "ann", Secrets: []string{key.ID}}}
	require.NoError(t, secrets.FollowSides(t.Context()))

	assert.NotContains(t, g.held, secret.GatewayName(key.ID, "w1"))
	assert.Equal(t, map[string][]string{"ann": {"errand-1", "w1"}}, g.errands)
	w.inHand = nil
	require.NoError(t, secrets.FollowSides(t.Context()))
	assert.Equal(t, map[string][]string{"ann": {"errand-1"}}, g.errands)
}

func TestPickForWorker_AnswersNamesAndIdentifiersAlone(t *testing.T) {
	secrets, _, _, _, added := lending(t)
	picked, err := secrets.PickForWorker(t.Context(), "ann", []string{"GitHub", " GitHub "})
	require.NoError(t, err)
	assert.Equal(t, []secret.Picked{{ID: added.ID, Name: "GitHub"}}, picked)
	assert.NotContains(t, fmt.Sprintf("%+v", picked), value)
}

func TestPickForWorker_RefusesWithTheReason(t *testing.T) {
	secrets, _, _, _, added := lending(t)
	claude(t, secrets, "ann")
	refused := func(bot, name string, want error) {
		t.Helper()
		picked, err := secrets.PickForWorker(t.Context(), bot, []string{name})
		require.ErrorIs(t, err, want)
		assert.Nil(t, picked)
		assert.NotContains(t, err.Error(), value)
	}
	refused("bob", "GitHub", secret.ErrPickNotHeld)
	refused("ann", "Mail", secret.ErrPickNotHeld)
	refused("ann", "Claude", secret.ErrPickNotHeld)

	second := github(t, secrets, "ann")
	refused("ann", "GitHub", secret.ErrPickAmbiguous)
	require.NoError(t, secrets.SetForWorkers(t.Context(), second.ID, "ann", false))
	picked, err := secrets.PickForWorker(t.Context(), "ann", []string{"GitHub"})
	require.NoError(t, err)
	assert.Equal(t, []secret.Picked{{ID: added.ID, Name: "GitHub"}}, picked)

	require.NoError(t, secrets.SetForWorkers(t.Context(), added.ID, "ann", false))
	refused("ann", "GitHub", secret.ErrPickKeptFromWorkers)
}

func TestPickForWorker_RefusesWhatTheBotIsNotAllowed(t *testing.T) {
	secrets, _ := withGateway(t, &gateway{held: map[string]kept{}}, secret.WithCheck(
		func(context.Context, string, string) (bool, time.Time, error) { return false, time.Time{}, nil }))
	github(t, secrets, "ann")
	_, err := secrets.PickForWorker(t.Context(), "ann", []string{"GitHub"})
	require.ErrorIs(t, err, secret.ErrPickNotAllowed)
}
