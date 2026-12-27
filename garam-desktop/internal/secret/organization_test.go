package secret_test

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/garamsh/sluice/egressapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/orgpolicy"
	orgpolicysqlite "github.com/garamsh/garam/garam-desktop/internal/orgpolicy/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// garam is the platform an organization decides at: it allows all, and
// answers nothing while silent, until its caller gives up, and denies all
// once it denies.
type garam struct{ silent, denies atomic.Bool }

func (g *garam) Account(ctx context.Context) (string, error) {
	if g.silent.Load() {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return "ada", nil
}

func (g *garam) CheckBot(_ context.Context, _, _ string, checks []orgpolicy.Check) ([]orgpolicy.Answer, error) {
	answers := make([]orgpolicy.Answer, len(checks))
	for i, c := range checks {
		answers[i] = orgpolicy.Answer{Check: c, Allow: !g.denies.Load()}
	}
	return answers, nil
}

// members are the bots registered with the organization acme.
type members []string

func (m members) Registration(_ context.Context, bot string) (string, string, bool, error) {
	return "acme", bot, slices.Contains(m, bot), nil
}

func (m members) decides(_ context.Context, bot string) (bool, error) {
	return slices.Contains(m, bot), nil
}

// governed is a hub whose bot ann an organization decides for, and bob
// none, each decision kept as the hub keeps it.
type governed struct {
	secret.Service
	decisions orgpolicy.Service
	garam     *garam
	keyring   *keyring
	// at is the hub's time.
	at atomic.Pointer[time.Time]
}

func governedWith(t *testing.T, g secret.Gateway) *governed {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "decisions.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	h := &governed{garam: &garam{}}
	h.pass(0)
	now := func() time.Time { return *h.at.Load() }
	h.decisions = orgpolicy.NewService(h.garam, members{"ann"}, orgpolicysqlite.New(db), now, orgpolicy.WithAskLimit(20*time.Millisecond))
	h.Service, h.keyring = withGateway(t, g, secret.WithClock(now), secret.WithOrganizations(members{"ann"}.decides),
		secret.WithCheck(func(ctx context.Context, bot, id string) (bool, time.Time, error) {
			d, err := h.decisions.Decide(ctx, bot, orgpolicy.Action(permission.ActionSecretUse), id)
			return !d.Covered || d.Allow, d.Until, err
		}))
	return h
}

func (h *governed) pass(d time.Duration) {
	at := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	if was := h.at.Load(); was != nil {
		at = was.Add(d)
	}
	h.at.Store(&at)
}

var refused = []egresssocket.Model{{Provider: "anthropic", Missing: egresssocket.MissingRefused}}

// What an organization allowed stands for a day where garam does not
// answer (bot ADR 0080 decision 4), counted from when it was fetched.
func TestSyncGateway_WhatAnOrganizationAllowedEndsAfterADayOfNoAnswer(t *testing.T) {
	for name, limit := range map[string]time.Duration{
		"the check answers without garam": 20 * time.Second,
		"the check has no answer in time": -time.Second,
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t)
			h := governedWith(t, p.gateway)
			key := claude(t, h, "ann", "bob")
			holds := func(bot string) {
				t.Helper()
				require.Len(t, p.models(t, bot), 1)
				assert.Equal(t, secret.GatewayName(key.ID, bot), p.models(t, bot)[0].Secret)
			}
			holds("ann")
			h.garam.silent.Store(true)
			secret.SetAskLimit(h.Service, limit)

			h.pass(23 * time.Hour)
			require.NoError(t, h.SyncGateway(t.Context()))
			holds("ann")
			h.pass(time.Hour)
			require.NoError(t, h.SyncGateway(t.Context()))
			holds("ann")

			h.pass(time.Second)
			require.NoError(t, h.SyncGateway(t.Context()))
			assert.Equal(t, refused, p.models(t, "ann"))
			assert.True(t, h.GatewayBehind())
			holds("bob")
		})
	}
}

// Nobody who signs in uses what the last account's organization allowed,
// though garam does not say what theirs does.
func TestForgetDecisions_AnotherAccountHasNoneOfTheLastOnesKeys(t *testing.T) {
	p := placeOf(t)
	h := governedWith(t, p.gateway)
	key := claude(t, h, "ann", "bob")
	require.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
	h.garam.silent.Store(true)

	require.NoError(t, h.decisions.Forget(t.Context(), ""))
	h.ForgetDecisions()
	assert.True(t, h.GatewayBehind())
	bound, err := h.Bindings(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"bob"}, slices.Collect(maps.Keys(bound)), "before garam is asked anew")
	require.NoError(t, h.SyncGateway(t.Context()))
	assert.Equal(t, refused, p.models(t, "ann"))
	assert.Equal(t, secret.GatewayName(key.ID, "bob"), p.models(t, "bob")[0].Secret)

	h.garam.silent.Store(false)
	require.NoError(t, h.SyncGateway(t.Context()))
	assert.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
}

func TestForgetDecisions_AnAnswerAskedForBeforeAllowsNothing(t *testing.T) {
	p := placeOf(t)
	asked, answer := make(chan struct{}), make(chan struct{})
	secrets, _ := withGateway(t, p.gateway, secret.WithOrganizations(members{"ann"}.decides),
		secret.WithCheck(func(context.Context, string, string) (bool, time.Time, error) {
			asked <- struct{}{}
			<-answer
			return true, time.Now().Add(time.Hour), nil
		}))
	key := claude(t, secrets)
	given := make(chan error, 1)
	go func() { given <- secrets.Give(t.Context(), key.ID, "ann") }()
	<-asked
	secrets.ForgetDecisions()
	close(answer)
	require.NoError(t, <-given)
	assert.Equal(t, refused, p.models(t, "ann"))

	go func() { given <- secrets.SyncGateway(t.Context()) }()
	<-asked
	require.NoError(t, <-given)
	assert.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
}

// A bot no organization decides for waits for none.
func TestSyncGateway_ABotOfNoOrganizationWaitsForNoOther(t *testing.T) {
	p := placeOf(t)
	open, _, _ := restartable(t)
	key := claude(t, open(p.gateway), "ann", "bob")
	require.NoError(t, p.gateway.UnlistModelKeys(t.Context()))
	bob := func() string { return p.models(t, "bob")[0].Secret }
	secrets := open(p.gateway, secret.WithOrganizations(members{"ann"}.decides),
		secret.WithCheck(func(_ context.Context, bot, _ string) (bool, time.Time, error) {
			if bot == "ann" {
				assert.True(t, p.listed(t))
				assert.Equal(t, secret.GatewayName(key.ID, "bob"), bob())
				assert.Equal(t, refused, p.models(t, "ann"))
			}
			return true, time.Now().Add(time.Hour), nil
		}))
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
}

// One organization that does not answer leaves another bot its turn.
func TestSyncGateway_OneCheckThatIsNotAnsweredHoldsNoOtherBack(t *testing.T) {
	p := placeOf(t)
	open, _, _ := restartable(t)
	key := claude(t, open(p.gateway), "ann", "bob")
	secrets := open(p.gateway, secret.WithOrganizations(members{"ann", "bob"}.decides),
		secret.WithCheck(func(ctx context.Context, bot, _ string) (bool, time.Time, error) {
			if bot == "ann" {
				<-ctx.Done()
				return false, time.Time{}, ctx.Err()
			}
			return true, time.Now().Add(time.Hour), ctx.Err()
		}))
	secret.SetAskLimit(secrets, 200*time.Millisecond)
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, refused, p.models(t, "ann"))
	require.Len(t, p.models(t, "bob"), 1)
	assert.Equal(t, secret.GatewayName(key.ID, "bob"), p.models(t, "bob")[0].Secret)
}

// Taking a copy out reads no value, so a locked keyring keeps none in the
// gateway that is allowed no longer.
func TestSyncGateway_WithALockedKeyringTakesOutWhatIsAllowedNoLonger(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	h := governedWith(t, g)
	added := github(t, h, "ann", "bob")
	h.garam.silent.Store(true)
	h.pass(25 * time.Hour)
	h.keyring.locked = true

	require.ErrorIs(t, h.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.True(t, h.GatewayWaits())
	assert.Equal(t, []string{secret.GatewayName(added.ID, "bob")}, slices.Sorted(maps.Keys(g.held)))
}

// A denial counts though the time to ask in ended before it was had.
func TestSyncGateway_ALateAnswerDeniesToo(t *testing.T) {
	p := placeOf(t)
	denies := false
	secrets, _ := withGateway(t, p.gateway, secret.WithCheck(func(ctx context.Context, _, _ string) (bool, time.Time, error) {
		if denies {
			<-ctx.Done()
			return false, time.Time{}, nil
		}
		return true, time.Time{}, nil
	}))
	key := claude(t, secrets, "ann")
	require.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
	denies = true
	secret.SetAskLimit(secrets, 20*time.Millisecond)
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, refused, p.models(t, "ann"))
}

// ordering notes what the lists counted as when a copy was dropped.
type ordering struct {
	secret.Gateway
	mu     sync.Mutex
	place  *place
	listed []bool
	t      *testing.T
}

func (o *ordering) Drop(ctx context.Context, id, bot string) (bool, error) {
	dropped, err := o.Gateway.Drop(ctx, id, bot)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.listed = append(o.listed, o.place.listed(o.t))
	return dropped, err
}

// A list with its key dropped names no key, which would run the bot on
// the owner's login.
func TestSyncGateway_WithALockedKeyringListsNoDroppedKeyAsComplete(t *testing.T) {
	p := placeOf(t)
	o := &ordering{Gateway: p.gateway, place: p, t: t}
	h := governedWith(t, o)
	claude(t, h, "ann", "bob")
	h.garam.silent.Store(true)
	h.pass(25 * time.Hour)
	h.keyring.locked = true

	require.ErrorIs(t, h.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	require.NotEmpty(t, o.listed)
	assert.NotContains(t, o.listed, true)
	assert.False(t, p.listed(t))
	assert.Empty(t, p.models(t, "ann"))
}

// The gateway outlives the app that filled it, and the next app may
// find the keyring locked.
func TestTakeBack_WithALockedKeyringEmptiesTheGatewayAnAppBeforeFilled(t *testing.T) {
	p := placeOf(t)
	open, k, _ := restartable(t)
	key := claude(t, open(p.gateway), "ann", "bob")
	require.Len(t, p.holds(), 2)
	k.locked = true
	next := open(egress.New(p.dir, confirmed))
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	require.Len(t, p.holds(), 2, "nothing was taken back yet")

	require.NoError(t, next.TakeBack(t.Context(), key.ID, "ann"))
	assert.Empty(t, p.holds())
	k.locked = false
	require.NoError(t, next.SyncGateway(t.Context()))
	assert.Len(t, p.holds(), 1, "bob has it still")

	require.NoError(t, next.Give(t.Context(), key.ID, "ann"))
	k.locked = true
	next = open(egress.New(p.dir, confirmed))
	p.off.Store(true)
	require.ErrorIs(t, next.TakeBack(t.Context(), key.ID, "bob"), secret.ErrGateway, "it may hold it still")
	p.off.Store(false)
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.Empty(t, p.holds())
}

// What an organization denies now goes from the gateway too where an
// app before gave it, and not before the organization was asked.
func TestSyncGateway_WithALockedKeyringEmptiesTheGatewayOfWhatIsDeniedNow(t *testing.T) {
	p := placeOf(t)
	open, k, _ := restartable(t)
	denies, holds := false, []int{}
	check := secret.WithCheck(func(_ context.Context, bot, _ string) (bool, time.Time, error) {
		holds = append(holds, len(p.holds()))
		return !denies || bot != "ann", time.Now().Add(time.Hour), nil
	})
	governs := secret.WithOrganizations(members{"ann"}.decides)
	p.table.Store(&egressapi.Table{})
	claude(t, open(p.gateway, check, governs), "ann", "bob")
	require.Len(t, p.holds(), 2)
	k.locked = true
	next := open(egress.New(p.dir, confirmed), check, governs)
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	require.Len(t, p.holds(), 2, "control: both are allowed")

	denies, holds = true, nil
	next = open(egress.New(p.dir, confirmed), check, governs)
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.Empty(t, p.holds())
	assert.Equal(t, []int{2, 2}, holds)
}

// The gateway of before still has its table where the first of this
// app's did not reach it.
func TestSyncGateway_WhoseTableWasNotTakenEmptiesTheGatewayOfWhatIsDeniedNow(t *testing.T) {
	p := placeOf(t)
	open, k, _ := restartable(t)
	key := claude(t, open(p.gateway), "ann", "bob")
	require.NoError(t, open(p.gateway).SyncGateway(t.Context()))
	other := open(&gateway{})
	require.NoError(t, other.TakeBack(t.Context(), key.ID, "ann"), "it knows nothing of this gateway")
	require.Len(t, p.holds(), 2)

	next := open(egress.New(p.dir, confirmed))
	p.refuses.Store(true)
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrGateway)
	p.refuses.Store(false)
	k.locked = true
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.Empty(t, p.holds())
}

// Nothing counts as denied before its organization was asked, whatever
// the syncs before came to, and the sync is tried again until it was.
func TestSyncGateway_WithALockedKeyringTakesNoUseThatWasNotAskedAboutForDenied(t *testing.T) {
	for name, before := range map[string]func(*testing.T, *place, secret.Service){
		"the gateway did not answer": func(t *testing.T, p *place, s secret.Service) {
			p.off.Store(true)
			require.ErrorIs(t, s.SyncGateway(t.Context()), secret.ErrGateway)
			p.off.Store(false)
		},
		"the decisions were forgotten": func(t *testing.T, _ *place, s secret.Service) {
			require.ErrorIs(t, s.SyncGateway(t.Context()), secret.ErrKeyringLocked)
			s.ForgetDecisions()
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := placeOf(t)
			open, k, _ := restartable(t)
			var mu sync.Mutex
			var holds []int
			check := secret.WithCheck(func(context.Context, string, string) (bool, time.Time, error) {
				mu.Lock()
				defer mu.Unlock()
				if p.table.Load() != nil {
					holds = append(holds, len(p.holds()))
				}
				return true, time.Now().Add(time.Hour), nil
			})
			governs := secret.WithOrganizations(members{"ann"}.decides)
			first := open(p.gateway, check, governs)
			claude(t, first, "ann", "bob")
			github(t, first, "ann")
			require.NoError(t, open(p.gateway, check, governs).SyncGateway(t.Context()))
			require.Len(t, p.holds(), 2)
			k.locked = true
			next := open(egress.New(p.dir, confirmed), check, governs)
			before(t, p, next)
			require.ErrorIs(t, next.FollowErrands(t.Context()), secret.ErrKeyringLocked)
			assert.True(t, next.GatewayBehind())
			holds = nil
			require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
			assert.Equal(t, []int{2, 2, 2}, holds)
			assert.Len(t, p.holds(), 2)
			assert.False(t, next.GatewayBehind())
		})
	}
}

// A sync that asked nothing counts as one that did for no later one.
func TestSyncGateway_ThatReachedNoGatewayLeavesTheUsesToBeAskedAbout(t *testing.T) {
	p := placeOf(t)
	open, k, _ := restartable(t)
	check := secret.WithCheck(func(context.Context, string, string) (bool, time.Time, error) {
		return true, time.Now().Add(time.Hour), nil
	})
	key := claude(t, open(p.gateway, check), "ann", "bob")
	k.locked = true
	next := open(egress.New(p.dir, confirmed), check)
	require.NoError(t, next.TakeBack(t.Context(), key.ID, "ann"))
	p.off.Store(true)
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrGateway)
	p.off.Store(false)
	require.ErrorIs(t, next.FollowErrands(t.Context()), secret.ErrKeyringLocked)
	assert.True(t, next.GatewayBehind())
	require.ErrorIs(t, next.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.False(t, next.GatewayBehind())
}

// A gateway that does not run now is not the only one that may have it.
func TestTakeBack_OfACopyThatMayStayFailsThoughNoGatewayIsReady(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	f := &stuck{Gateway: g}
	secrets, _ := withGateway(t, f)
	added := github(t, secrets, "ann")
	g.off, f.stuck = true, true
	require.ErrorIs(t, secrets.TakeBack(t.Context(), added.ID, "ann"), secret.ErrGateway)
	assert.True(t, secrets.GatewayBehind())
	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrGateway)
	assert.True(t, secrets.GatewayBehind())
	f.stuck = false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.False(t, secrets.GatewayBehind())
}

// A gateway given no copy since the start holds none to take back.
func TestTakeBack_WithAKeyringLockedSinceTheStartIsDone(t *testing.T) {
	p := placeOf(t)
	open, k, _ := restartable(t)
	key := claude(t, open(p.gateway), "ann", "bob")
	k.locked = true
	g := &gateway{held: map[string]kept{}}
	secrets := open(untold{g})
	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrKeyringLocked)

	require.NoError(t, secrets.TakeBack(t.Context(), key.ID, "ann"))
	k.locked = false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, []string{secret.GatewayName(key.ID, "bob")}, slices.Sorted(maps.Keys(g.held)))

	require.NoError(t, secrets.Give(t.Context(), key.ID, "ann"))
	k.locked = true
	secrets = open(failing{g})
	require.ErrorIs(t, secrets.TakeBack(t.Context(), key.ID, "bob"), secret.ErrKeyringLocked, "the gateway may hold it still")
	assert.True(t, secrets.GatewayBehind())
}

// A keyring that gives no value says nothing of the copies that need
// none to go.
func TestSyncGateway_WithAKeyringThatDoesNotAnswerTakesOutWhatIsNotAllowedNow(t *testing.T) {
	broken := errors.New("the keyring did not answer")
	for name, tt := range map[string]struct {
		change func(h *governed)
		err    error
		behind bool
	}{
		"locked, denied": {func(h *governed) { h.garam.denies.Store(true); h.pass(time.Hour); h.keyring.locked = true }, secret.ErrKeyringLocked, false},
		"broken, denied": {func(h *governed) { h.garam.denies.Store(true); h.pass(time.Hour); h.keyring.fails = broken }, broken, true},
		"absent, denied": {func(h *governed) {
			h.garam.denies.Store(true)
			h.pass(time.Hour)
			h.keyring.fails = secret.ErrNoKeyring
		}, secret.ErrNoKeyring, true},
		"broken, too old": {func(h *governed) { h.garam.silent.Store(true); h.pass(25 * time.Hour); h.keyring.fails = broken }, broken, true},
	} {
		t.Run(name, func(t *testing.T) {
			g := &gateway{held: map[string]kept{}}
			h := governedWith(t, g)
			added := github(t, h, "ann", "bob")
			tt.change(h)
			require.ErrorIs(t, h.SyncGateway(t.Context()), tt.err)
			assert.Equal(t, []string{secret.GatewayName(added.ID, "bob")}, slices.Sorted(maps.Keys(g.held)))
			assert.Equal(t, tt.behind, h.GatewayBehind(), "a locked one is waited for")
		})
	}
}

// A copy that stayed is gone at the next try, with the keyring locked
// still.
func TestTakeBack_WithALockedKeyringIsTriedAgainUntilTheCopyIsGone(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	f := &stuck{Gateway: g}
	secrets, k := withGateway(t, f)
	added := github(t, secrets, "ann", "bob")
	k.locked, f.stuck = true, true
	err := secrets.TakeBack(t.Context(), added.ID, "ann")
	require.ErrorIs(t, err, secret.ErrKeyringLocked)
	require.ErrorIs(t, err, secret.ErrGateway)
	assert.True(t, secrets.GatewayBehind())
	assert.True(t, secrets.GatewayWaits())
	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrGateway)
	assert.True(t, secrets.GatewayBehind())

	f.stuck = false
	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.Equal(t, []string{secret.GatewayName(added.ID, "bob")}, slices.Sorted(maps.Keys(g.held)))
	assert.False(t, secrets.GatewayBehind())
	assert.True(t, secrets.GatewayWaits())
}

// What a bot was allowed as the owner's alone does not stand once an
// organization decides for it and has not answered.
func TestSyncGateway_ABotThatJoinsAnOrganizationKeepsNoAllowanceOfBefore(t *testing.T) {
	p := placeOf(t)
	joined, silent := false, false
	secrets, _ := withGateway(t, p.gateway,
		secret.WithOrganizations(func(_ context.Context, bot string) (bool, error) { return joined && bot == "ann", nil }),
		secret.WithCheck(func(ctx context.Context, bot, _ string) (bool, time.Time, error) {
			if silent && bot == "ann" {
				<-ctx.Done()
				return false, time.Time{}, ctx.Err()
			}
			return true, time.Time{}, nil
		}))
	key := claude(t, secrets, "ann", "bob")
	require.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
	joined, silent = true, true
	secret.SetAskLimit(secrets, 20*time.Millisecond)

	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, refused, p.models(t, "ann"))
	assert.Equal(t, secret.GatewayName(key.ID, "bob"), p.models(t, "bob")[0].Secret)

	joined, silent = false, false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, secret.GatewayName(key.ID, "ann"), p.models(t, "ann")[0].Secret)
}

// stuck is a gateway that drops no copy while it is stuck.
type stuck struct {
	secret.Gateway
	stuck bool
}

func (s *stuck) Drop(ctx context.Context, id, bot string) (bool, error) {
	if s.stuck {
		return true, errors.New("the gateway did not answer")
	}
	return s.Gateway.Drop(ctx, id, bot)
}

// untold is a gateway that was given no copy to drop.
type untold struct{ secret.Gateway }

func (untold) Drop(context.Context, string, string) (bool, error) { return false, nil }

// failing is a gateway that does not drop a copy.
type failing struct{ secret.Gateway }

func (failing) Drop(context.Context, string, string) (bool, error) {
	return true, errors.New("the gateway did not answer")
}
