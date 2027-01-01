package secret_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// workers is the secret.Sides a test sets the workers of.
type workers struct {
	all   []secret.SideUse
	fails error
}

func (w *workers) Workers(context.Context) ([]secret.SideUse, error) { return w.all, w.fails }

// working is a worker with a turn in hand that picked ids.
func working(side, bot string, ids ...string) secret.SideUse {
	return secret.SideUse{Side: side, Bot: bot, InHand: true, Secrets: ids}
}

// lending is a hub whose secret GitHub the bot ann is given, and picked
// for ann's worker w1, which has a turn in hand.
func lending(t *testing.T, opts ...secret.Option) (secret.Service, *gateway, *keyring, *workers, secret.Secret) {
	t.Helper()
	g := &gateway{held: map[string]kept{}}
	w := &workers{}
	secrets, k := withGateway(t, g, append(opts, secret.WithSides(w))...)
	added := github(t, secrets, "ann")
	w.all = []secret.SideUse{working("w1", "ann", added.ID)}
	require.NoError(t, secrets.FollowSides(t.Context()))
	require.Contains(t, g.held, secret.GatewayName(added.ID, "w1"), "the control: it is lent")
	return secrets, g, k, w, added
}

func TestFollowSides_LendsAWorkerNothingUnlessAllFourHold(t *testing.T) {
	for name, without := range map[string]func(*testing.T, secret.Service, *workers, secret.Secret){
		"its bot is given it": func(t *testing.T, s secret.Service, w *workers, k secret.Secret) {
			w.all[0].Bot = "bob"
		},
		"it was picked": func(_ *testing.T, _ secret.Service, w *workers, _ secret.Secret) {
			w.all[0].Secrets = nil
		},
		"the switch is on": func(t *testing.T, s secret.Service, _ *workers, k secret.Secret) {
			require.NoError(t, s.SetForWorkers(t.Context(), k.ID, "ann", false))
		},
		"a turn of it is in hand": func(_ *testing.T, _ secret.Service, w *workers, _ secret.Secret) {
			w.all[0].InHand = false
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
	w.all = nil
	k.locked = true
	require.ErrorIs(t, secrets.FollowSides(t.Context()), secret.ErrKeyringLocked)
	assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "ann"))
}

// A worker at work keeps its copy while no value can be read.
func TestFollowSides_KeepsAWorkingWorkersCopyWhileTheKeyringIsLocked(t *testing.T) {
	secrets, g, k, _, added := lending(t)
	k.locked = true
	require.ErrorIs(t, secrets.FollowSides(t.Context()), secret.ErrKeyringLocked)
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "w1"))
}

// Nor does a start of the app with the keyring locked forget it.
func TestSyncGateway_KeepsAWorkingWorkersCopyOfAnAppBefore(t *testing.T) {
	open, k, _ := restartable(t)
	g, w := &gateway{held: map[string]kept{}}, &workers{}
	before := open(g, secret.WithSides(w))
	added := github(t, before, "ann")
	w.all = []secret.SideUse{working("w1", "ann", added.ID)}
	require.NoError(t, before.FollowSides(t.Context()))

	k.locked, g.earlier = true, true
	require.ErrorIs(t, open(g, secret.WithSides(w)).SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "w1"))
}

// Where the workers cannot be told, theirs alone go: the bots' table is
// set, and each worker keeps its way to its bot's model.
func TestFollowSides_LeavesNoWorkerACopyWhereTheWorkersCannotBeTold(t *testing.T) {
	secrets, g, _, w, added := lending(t)
	bob := github(t, secrets, "bob")
	g.held = map[string]kept{secret.GatewayName(added.ID, "w1"): {}}
	w.fails = errors.New("the database is gone")
	require.ErrorIs(t, secrets.FollowSides(t.Context()), w.fails)
	assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "ann"))
	assert.Contains(t, g.held, secret.GatewayName(bob.ID, "bob"))
	assert.Equal(t, map[string][]string{"ann": {"w1"}}, g.errands)
	assert.True(t, secrets.GatewayBehind())
	assert.Zero(t, g.unlisted)
}

// A start of the app that cannot tell the workers does not know whose
// lists of model keys are missing, so none counts as listed.
func TestFollowSides_ListsNoModelKeysWhereNoWorkerWasToldOfYet(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g, secret.WithSides(&workers{fails: errors.New("not yet")}))
	require.Error(t, secrets.FollowSides(t.Context()))
	assert.Equal(t, 1, g.unlisted)
}

// reads fails the read named by fails of the hub's.
type reads struct {
	secret.Repository
	secret.Grants
	fails string
}

var errRead = errors.New("the database is gone")

func (r *reads) List(ctx context.Context) ([]secret.Secret, error) {
	if r.fails == "secrets" {
		return nil, errRead
	}
	return r.Repository.List(ctx)
}

func (r *reads) KeptFromWorkers(ctx context.Context, id string) ([]string, error) {
	if r.fails == "switches" {
		return nil, errRead
	}
	return r.Repository.KeptFromWorkers(ctx, id)
}

func (r *reads) Principals(ctx context.Context, action permission.Action, resource string) ([]string, error) {
	if r.fails == "grants" {
		return nil, errRead
	}
	return r.Grants.Principals(ctx, action, resource)
}

func TestFollowSides_LeavesNoWorkerACopyWhereAReadFails(t *testing.T) {
	for _, failing := range []string{"secrets", "switches", "grants", "errands", "a context that ended"} {
		t.Run(failing, func(t *testing.T) {
			r := &reads{}
			open, _, _ := restartableOver(t, func(repository secret.Repository, grants secret.Grants) (secret.Repository, secret.Grants) {
				r.Repository, r.Grants = repository, grants
				return r, r
			})
			g, w := &gateway{held: map[string]kept{}}, &workers{}
			secrets := open(g, secret.WithSides(w), secret.WithErrands(func(context.Context) (map[string][]string, error) {
				if r.fails == "errands" {
					return nil, errRead
				}
				return nil, nil
			}))
			added := github(t, secrets, "ann")
			w.all = []secret.SideUse{working("w1", "ann", added.ID)}
			require.NoError(t, secrets.FollowSides(t.Context()))
			require.Contains(t, g.held, secret.GatewayName(added.ID, "w1"), "the control: it is lent")

			ctx, end := context.WithCancel(t.Context())
			defer end()
			if failing == "a context that ended" {
				w.all = nil
				end()
			}
			r.fails = failing
			require.Error(t, secrets.FollowSides(ctx))
			assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
			assert.Contains(t, g.held, secret.GatewayName(added.ID, "ann"))
		})
	}
}

func TestFollowSides_LeavesOutAWorkerWhoseNameIsNotItsOwn(t *testing.T) {
	for name, odd := range map[string][]secret.SideUse{
		"answered twice":       {working("w1", "ann"), working("w1", "ann")},
		"no name":              {working("", "ann")},
		"no bot":               {working("w1", "")},
		"its bot's own name":   {working("ann", "ann")},
		"another bot's name":   {working("bob", "ann")},
		"an errand's name":     {working("errand-1", "ann")},
		"the name of a worker": {working("w1", "ann"), working("w3", "w1")},
	} {
		t.Run(name, func(t *testing.T) {
			secrets, g, _, w, added := lending(t, secret.WithErrands(func(context.Context) (map[string][]string, error) {
				return map[string][]string{"ann": {"errand-1"}}, nil
			}))
			bob := github(t, secrets, "bob")
			for i := range odd {
				odd[i].Secrets = []string{added.ID}
			}
			w.all = append(odd, working("w2", "ann", added.ID))
			require.Error(t, secrets.FollowSides(t.Context()))

			names := []string{}
			for held := range g.held {
				names = append(names, held)
			}
			assert.ElementsMatch(t, []string{
				secret.GatewayName(added.ID, "ann"), secret.GatewayName(bob.ID, "bob"), secret.GatewayName(added.ID, "w2"),
			}, names)
		})
	}
}

// What was picked names the secret that was there then: one added after
// it, though by the same name, is not it. The same one taken back and
// given again is.
func TestFollowSides_LendsNoSecretAddedInAnothersPlace(t *testing.T) {
	secrets, g, _, _, added := lending(t)
	require.NoError(t, secrets.TakeBack(t.Context(), added.ID, "ann"))
	require.NoError(t, secrets.Give(t.Context(), added.ID, "ann"))
	require.Contains(t, g.held, secret.GatewayName(added.ID, "w1"), "the same one is lent again")

	require.NoError(t, secrets.Remove(t.Context(), added.ID))
	second := github(t, secrets, "ann")
	assert.NotEqual(t, added.ID, second.ID)
	require.NoError(t, secrets.FollowSides(t.Context()))
	assert.Equal(t, []string{secret.GatewayName(second.ID, "ann")}, slices.Collect(maps.Keys(g.held)))
}

// A switch turned off answers no success while a copy may stay.
func TestSetForWorkers_FailsWhereTheCopyStays(t *testing.T) {
	t.Run("of this app", func(t *testing.T) {
		secrets, g, k, _, added := lending(t)
		k.locked, g.dropFails = true, errors.New("it does not answer")
		require.ErrorIs(t, secrets.SetForWorkers(t.Context(), added.ID, "ann", false), secret.ErrGateway)
	})
	t.Run("of an app before, once the check ran", func(t *testing.T) {
		open, k, _ := restartable(t)
		g, w := &gateway{held: map[string]kept{}}, &workers{}
		before := open(g, secret.WithSides(w))
		added := github(t, before, "ann")
		w.all = []secret.SideUse{working("w1", "ann", added.ID)}
		require.NoError(t, before.FollowSides(t.Context()))

		after := open(g, secret.WithSides(w))
		k.locked, g.earlier = true, true
		require.ErrorIs(t, after.SyncGateway(t.Context()), secret.ErrKeyringLocked)
		g.earlier, g.leaveFails = true, errors.New("it does not answer")
		require.ErrorIs(t, after.SetForWorkers(t.Context(), added.ID, "ann", false), secret.ErrGateway)
	})
	t.Run("of an app before", func(t *testing.T) {
		open, k, _ := restartable(t)
		g, w := &gateway{held: map[string]kept{}}, &workers{}
		before := open(g, secret.WithSides(w))
		added := github(t, before, "ann")
		w.all = []secret.SideUse{working("w1", "ann", added.ID)}
		require.NoError(t, before.FollowSides(t.Context()))

		after := open(g, secret.WithSides(w))
		k.locked, g.earlier, g.leaveFails = true, true, errors.New("it does not answer")
		require.ErrorIs(t, after.SetForWorkers(t.Context(), added.ID, "ann", false), secret.ErrGateway)
		require.Contains(t, g.held, secret.GatewayName(added.ID, "w1"))
		g.leaveFails = nil
		require.NoError(t, after.SetForWorkers(t.Context(), added.ID, "ann", false))
		assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
	})
}

// The switch takes the copy itself: the sync after it, which may fail
// before it drops any, is not waited for.
func TestSetForWorkers_TakesTheCopyThoughTheSyncFails(t *testing.T) {
	secrets, g, k, _, added := lending(t)
	require.NoError(t, secrets.SyncGateway(t.Context()), "a check ran, so the sync has Leave tell the gateway first")
	k.locked, g.leaveFails = true, errors.New("it does not answer")
	require.ErrorIs(t, secrets.SetForWorkers(t.Context(), added.ID, "ann", false), secret.ErrGateway)
	assert.NotContains(t, g.held, secret.GatewayName(added.ID, "w1"))
	assert.Contains(t, g.held, secret.GatewayName(added.ID, "ann"))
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
	w.all = []secret.SideUse{working("w1", "ann", key.ID)}
	require.NoError(t, secrets.FollowSides(t.Context()))

	assert.NotContains(t, g.held, secret.GatewayName(key.ID, "w1"))
	assert.Equal(t, map[string][]string{"ann": {"errand-1", "w1"}}, g.errands)
	w.all[0].InHand = false
	require.NoError(t, secrets.FollowSides(t.Context()))
	assert.Equal(t, map[string][]string{"ann": {"errand-1", "w1"}}, g.errands, "a worker that waits reaches the model")
	w.all = nil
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
