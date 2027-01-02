package secret_test

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	messagesqlite "github.com/garamsh/garam/garam-desktop/internal/message/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	permissionsqlite "github.com/garamsh/garam/garam-desktop/internal/permission/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
	"github.com/garamsh/garam/garam-desktop/internal/secret/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/errorx"
)

// kept is what a gateway holds of one secret: a model key's with its
// LLM settings.
type kept struct {
	value string
	sites []string
	llm   *secret.LLM
	// paused is until when it is not put in, zero where it is.
	paused time.Time
}

// gateway is the egress gateway's table as a map, by the copy's name.
// refuse fails every Set; off is a PC whose gateway is not ready;
// deletes are the names each Set dropped, in order.
type gateway struct {
	held     map[string]kept
	refuse   bool
	off      bool
	deletes  []string
	unlisted int
	// earlier says that held is what an app before this one gave, which
	// Leave forgets all of where it names not each.
	earlier               bool
	dropFails, leaveFails error
	// noKeys counts the times it was told no bot has a model key.
	noKeys int
	// errands are the bots that do errands it was last given.
	errands map[string][]string
}

func (g *gateway) HoldNoModelKeys(context.Context) error {
	g.noKeys++
	return nil
}

func (g *gateway) Drop(_ context.Context, id, bot string) (bool, error) {
	if g.dropFails != nil {
		return false, g.dropFails
	}
	if g.held == nil || g.off || g.refuse {
		return false, nil
	}
	name := secret.GatewayName(id, bot)
	if _, ok := g.held[name]; ok {
		g.deletes = append(g.deletes, name)
		delete(g.held, name)
	}
	return true, nil
}

func (g *gateway) Leave(_ context.Context, names []string, _ map[string]time.Time) error {
	if g.leaveFails != nil || !g.earlier {
		return g.leaveFails
	}
	for name := range g.held {
		if !slices.Contains(names, name) {
			clear(g.held)
		}
	}
	return nil
}

func (g *gateway) Pause(_ context.Context, spent map[string]time.Time) error {
	for name, k := range g.held {
		k.paused = spent[name]
		g.held[name] = k
	}
	return nil
}

func (g *gateway) UnlistModelKeys(context.Context) error { return nil }

func (g *gateway) Ready(context.Context) (bool, error) { return !g.off, nil }

// SetUnlisted is Set, counted.
func (g *gateway) SetUnlisted(ctx context.Context, copies []secret.Copy, errands map[string][]string) (secret.LeftOut, error) {
	g.unlisted++
	return g.Set(ctx, copies, errands)
}

func (g *gateway) Set(_ context.Context, copies []secret.Copy, errands map[string][]string) (secret.LeftOut, error) {
	if g.refuse {
		return nil, errorx.New(errorx.KindInvalidArgument, "the gateway refused the table")
	}
	next := map[string]kept{}
	for _, c := range copies {
		if c.Missing != "" {
			continue
		}
		next[c.Binding.Gateway] = kept{value: string(c.Value), sites: slices.Clone(c.Binding.Sites), llm: c.LLM, paused: c.SpentUntil}
	}
	for _, name := range slices.Sorted(maps.Keys(g.held)) {
		if _, ok := next[name]; !ok {
			g.deletes = append(g.deletes, name)
		}
	}
	g.held, g.errands, g.earlier = next, errands, false
	return nil, nil
}

// withGateway is a hub over a database of its own whose secrets keep
// their HTTP values in g too.
func withGateway(t *testing.T, g secret.Gateway, opts ...secret.Option) (secret.Service, *keyring) {
	t.Helper()
	secrets, k, _ := withGatewayRepository(t, g, opts...)
	return secrets, k
}

// withGatewayRepository is withGateway with the repository the hub
// keeps its secrets in.
func withGatewayRepository(t *testing.T, g secret.Gateway, opts ...secret.Option) (secret.Service, *keyring, secret.Repository) {
	t.Helper()
	open, k, repository := restartable(t)
	return open(g, opts...), k, repository
}

// restartable is a hub over a database of its own, whose secrets each open
// starts anew, as a start of the app does.
func restartable(t *testing.T) (open func(secret.Gateway, ...secret.Option) secret.Service, _ *keyring, _ secret.Repository) {
	t.Helper()
	return restartableOver(t, func(r secret.Repository, g secret.Grants) (secret.Repository, secret.Grants) { return r, g })
}

// restartableOver is restartable whose hub reads through what wrap makes
// of its repository and grants.
func restartableOver(t *testing.T, wrap func(secret.Repository, secret.Grants) (secret.Repository, secret.Grants)) (
	open func(secret.Gateway, ...secret.Option) secret.Service, _ *keyring, _ secret.Repository) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	for _, name := range []string{"ann", "bob"} {
		_, err = participants.CreateBot(t.Context(), participant.NewBot{Name: name})
		require.NoError(t, err)
	}
	permissions := permission.NewService(permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now)
	messages := message.NewService(messagesqlite.New(db), participants, permissions, daemon{}, time.Now)
	k := &keyring{values: map[string]string{}}
	repository := sqlite.New(db)
	read, grants := wrap(repository, permissions)
	return func(g secret.Gateway, opts ...secret.Option) secret.Service {
		return secret.NewService(read, k, grants, messages, nil, append([]secret.Option{secret.WithGateway(g)}, opts...)...)
	}, k, repository
}

// claude adds a model key of Anthropic's for two models and gives it to
// bots.
func claude(t *testing.T, secrets secret.Service, bots ...string) secret.Secret {
	t.Helper()
	added, err := secrets.Add(t.Context(), secret.NewSecret{
		Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: value,
		AllowedModels: []string{"claude-sonnet-5-5", "claude-opus-5-5"}, Limits: secret.Limits{TokensPerDay: 1000},
	})
	require.NoError(t, err)
	for _, bot := range bots {
		require.NoError(t, secrets.Give(t.Context(), added.ID, bot))
	}
	return added
}

// github adds an HTTP secret for api.github.com and gives it to bots.
func github(t *testing.T, secrets secret.Service, bots ...string) secret.Secret {
	t.Helper()
	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})
	require.NoError(t, err)
	for _, bot := range bots {
		require.NoError(t, secrets.Give(t.Context(), added.ID, bot))
	}
	return added
}

// Each bot given an HTTP secret has a copy of its own in the gateway,
// and a secret given to none has none (ADR-0296).
func TestGive_KeepsACopyOfAnHTTPSecretForEachBotGivenIt(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)

	added := github(t, secrets)
	assert.Empty(t, g.held, "a secret given to no bot has no copy")
	require.NoError(t, secrets.Give(t.Context(), added.ID, "ann"))
	require.NoError(t, secrets.Give(t.Context(), added.ID, "bob"))

	assert.Equal(t, map[string]kept{
		secret.GatewayName(added.ID, "ann"): {value: value, sites: []string{"api.github.com"}},
		secret.GatewayName(added.ID, "bob"): {value: value, sites: []string{"api.github.com"}},
	}, g.held)
	assert.NotEqual(t, secret.GatewayName(added.ID, "ann"), secret.GatewayName(added.ID, "bob"))
}

// A model key given to a bot has a copy of its own for the LLM gateway,
// with the key's LLM settings, and a secret of another kind, kept from
// before ADR-0324, has none.
func TestGive_KeepsAModelKeyWithItsLLMSettingsAndNoOtherSecret(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, k, repository := withGatewayRepository(t, g)

	model := claude(t, secrets, "ann")
	other := secret.Secret{ID: "database", Name: "Database", Kind: secret.KindOther}
	require.NoError(t, repository.Add(t.Context(), other))
	require.NoError(t, k.Set(t.Context(), "secret/"+other.ID, value))
	require.ErrorIs(t, secrets.Give(t.Context(), other.ID, "ann"), secret.ErrNoRoute)
	require.NoError(t, secrets.SyncGateway(t.Context()))

	assert.Equal(t, map[string]kept{secret.GatewayName(model.ID, "ann"): {
		value: value, sites: []string{"api.anthropic.com"},
		llm: &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"claude-sonnet-5-5", "claude-opus-5-5"}},
	}}, g.held)
}

// A model key kept from before a key had to name its models has no copy
// the LLM gateway would refuse, and bringing the gateway in step says
// so, past the copies it does put (ADR-0314).
func TestSyncGateway_KeepsNoCopyOfAModelKeyThatNamesNoModel(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _, repository := withGatewayRepository(t, g)
	model := claude(t, secrets, "ann")
	http := github(t, secrets, "ann")
	before, err := repository.Get(t.Context(), model.ID)
	require.NoError(t, err)
	before.AllowedModels = nil
	require.NoError(t, repository.Change(t.Context(), before))

	err = secrets.SyncGateway(t.Context())

	require.ErrorIs(t, err, secret.ErrNoModels)
	assert.ErrorContains(t, err, model.ID)
	assert.Equal(t, []string{secret.GatewayName(http.ID, "ann")}, slices.Sorted(maps.Keys(g.held)))
}

// Taking a secret back from a bot deletes that bot's copy alone, which
// its Machine binds, so the gateway refuses it at once (mvmd MA-53).
func TestTakeBack_ForgetsThatBotsCopyAlone(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added := github(t, secrets, "ann", "bob")

	require.NoError(t, secrets.TakeBack(t.Context(), added.ID, "ann"))

	assert.Equal(t, []string{secret.GatewayName(added.ID, "bob")}, slices.Sorted(maps.Keys(g.held)))
	assert.Equal(t, []string{secret.GatewayName(added.ID, "ann")}, g.deletes)
}

func TestGive_AnswersErrGatewayWhereTheGatewayRefusesTheCopy(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, k := withGateway(t, g)
	added := github(t, secrets)
	g.refuse = true

	err := secrets.Give(t.Context(), added.ID, "ann")

	require.ErrorIs(t, err, secret.ErrGateway)
	assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err))
	assert.NotContains(t, err.Error(), value)
	assert.Equal(t, value, k.values["secret/github"], "the keyring keeps the value")
	assert.Empty(t, g.held, "a refused table changes nothing the gateway kept")
}

func TestGiveWhole_ThatTheGatewayRefusedLeavesTheBotWithoutTheSecret(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added := claude(t, secrets, "bob")
	g.refuse = true
	require.ErrorIs(t, secrets.GiveWhole(t.Context(), added.ID, "ann"), secret.ErrGateway)
	require.ErrorIs(t, secrets.GiveWhole(t.Context(), added.ID, "bob"), secret.ErrGateway)
	g.refuse = false

	require.NoError(t, secrets.SyncGateway(t.Context()))

	assert.Equal(t, []string{secret.GatewayName(added.ID, "bob")}, slices.Sorted(maps.Keys(g.held)),
		"ann is not given it, and bob, who held it before, keeps it")
}

func TestChange_PutsTheNewSitesWithTheValueTheKeyringHolds(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added := github(t, secrets, "ann")
	name := secret.GatewayName(added.ID, "ann")

	_, err := secrets.Change(t.Context(), added.ID, secret.Change{Name: "GitHub", Sites: []string{"uploads.github.com"}})
	require.NoError(t, err)
	assert.Equal(t, kept{value: value, sites: []string{"uploads.github.com"}}, g.held[name])

	_, err = secrets.Change(t.Context(), added.ID, secret.Change{Name: "GitHub", Value: "ghp_new", Sites: []string{"uploads.github.com"}})
	require.NoError(t, err)
	assert.Equal(t, kept{value: "ghp_new", sites: []string{"uploads.github.com"}}, g.held[name])
}

func TestAddChangeAndRemove_AskNothingOfAGatewayThatIsNotReady(t *testing.T) {
	g := &gateway{held: map[string]kept{}, refuse: true, off: true}
	secrets, k := withGateway(t, g)

	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Local", Value: value, Sites: []string{"192.0.2.10"}})
	require.NoError(t, err)
	require.NoError(t, secrets.Give(t.Context(), added.ID, "ann"))
	reads := k.reads
	_, err = secrets.Change(t.Context(), added.ID, secret.Change{Name: "Local", Sites: []string{"192.0.2.11"}})
	require.NoError(t, err)
	assert.Equal(t, reads, k.reads, "a change with no value reads no keyring for a gateway that is not ready")
	require.NoError(t, secrets.SyncGateway(t.Context()))
	require.NoError(t, secrets.Remove(t.Context(), added.ID))
	assert.Empty(t, g.held)
	assert.Empty(t, g.deletes)
}

func TestRemove_HasTheGatewayForgetTheCopiesAfterTheHub(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added := github(t, secrets, "ann")
	g.refuse = true

	err := secrets.Remove(t.Context(), added.ID)

	require.ErrorIs(t, err, secret.ErrGateway)
	listed, err := secrets.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed, "the hub forgets the secret though the gateway did not")

	g.refuse = false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Empty(t, g.held, "bringing the gateway in step forgets it there")
}

func TestSyncGateway_PutsEveryCopyAndForgetsEveryOther(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, k := withGateway(t, g)
	kept1 := github(t, secrets, "ann")
	gone, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Gone", Value: value, Sites: []string{"api.example.com"}})
	require.NoError(t, err)
	require.NoError(t, secrets.Give(t.Context(), gone.ID, "ann"))
	delete(k.values, "secret/"+gone.ID)
	g.held["github"] = kept{value: "old", sites: []string{"api.github.com"}}
	g.deletes = nil

	require.NoError(t, secrets.SyncGateway(t.Context()))

	assert.Equal(t, map[string]kept{secret.GatewayName(kept1.ID, "ann"): {value: value, sites: []string{"api.github.com"}}}, g.held)
	assert.ElementsMatch(t, []string{secret.GatewayName(gone.ID, "ann"), "github"}, g.deletes,
		"a copy whose value the keyring lost, and the one name of a secret kept before copies, are forgotten")
}

// A bot's bindings are its copies with their stand-ins, and a bot the
// permission check refuses now, as its organization may, has none.
func TestBindings_AreEachAllowedBotsCopiesWithTheirStandIns(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g, secret.WithCheck(func(_ context.Context, bot, _ string) (bool, time.Time, error) {
		return bot != "bob", time.Time{}, nil
	}))
	added := github(t, secrets, "ann", "bob")

	bound, err := secrets.Bindings(t.Context())
	require.NoError(t, err)

	assert.Equal(t, map[string][]secret.Binding{"ann": {{
		Secret: added.ID, Gateway: secret.GatewayName(added.ID, "ann"),
		Placeholder: secret.StandIn(added.ID, "ann"), Sites: []string{"api.github.com"},
	}}}, bound)
	assert.Equal(t, []string{secret.GatewayName(added.ID, "ann")}, slices.Sorted(maps.Keys(g.held)), "bob's copy is not kept")
	assert.Len(t, secret.StandIn(added.ID, "ann"), len(secret.StandIn("x", "y")), "every stand-in is of one length")
}

// A model key's binding names its model API and the stand-in the bot's
// engine sends the gateway's LLM listener as its key (bot ADR 0096).
func TestBindings_OfAModelKeyNameItsModelAPIAndItsStandIn(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added := claude(t, secrets, "ann")

	bound, err := secrets.Bindings(t.Context())
	require.NoError(t, err)

	assert.Equal(t, map[string][]secret.Binding{"ann": {{
		Secret: added.ID, Gateway: secret.GatewayName(added.ID, "ann"), Placeholder: secret.StandIn(added.ID, "ann"),
		Sites: []string{"api.anthropic.com"}, Model: secret.ProviderAnthropic,
	}}}, bound)
}

// Taking a secret back reads no value, so a locked keyring does not leave
// the bot its use.
func TestTakeBack_WithALockedKeyringTakesTheCopyOut(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, k := withGateway(t, g)
	added := github(t, secrets, "ann", "bob")
	k.locked = true

	require.NoError(t, secrets.TakeBack(t.Context(), added.ID, "ann"))
	assert.Equal(t, []string{secret.GatewayName(added.ID, "bob")}, slices.Sorted(maps.Keys(g.held)))

	require.ErrorIs(t, secrets.SyncGateway(t.Context()), secret.ErrKeyringLocked)
	assert.True(t, secrets.GatewayWaits())
	k.locked = false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.False(t, secrets.GatewayWaits())
}

// The daemon waits to be told of every bot's model key, so a PC whose
// gateway does not run says that none was given, and one whose owner
// gave a key says nothing until the gateway holds it.
func TestSyncGateway_TellsThatNoBotHasAModelKeyWhereTheGatewayDoesNotRun(t *testing.T) {
	g := &gateway{held: map[string]kept{}, off: true}
	secrets, k := withGateway(t, g)
	github(t, secrets, "ann")
	model := claude(t, secrets)
	g.noKeys, k.locked, k.reads = 0, true, 0

	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Equal(t, 1, g.noKeys, "a key given to no bot is none")
	assert.Zero(t, k.reads, "no value is read for it")

	require.NoError(t, secrets.Give(t.Context(), model.ID, "ann"))
	g.noKeys = 0
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Zero(t, g.noKeys, "ann's key is not known to the daemon")
	assert.Empty(t, g.held)
}
