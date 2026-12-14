package secret_test

import (
	"context"
	"errors"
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

// kept is what a gateway holds of one secret.
type kept struct {
	value string
	sites []string
}

// gateway is mvmd's egress gateway as a map. refuse fails every Put and
// Delete; off is a PC whose gateway is not ready.
type gateway struct {
	held    map[string]kept
	refuse  bool
	off     bool
	deletes []string
}

func (g *gateway) Ready(context.Context) (bool, error) { return !g.off, nil }

func (g *gateway) Put(_ context.Context, id string, v secret.Value, sites []string) error {
	if g.refuse {
		return errorx.New(errorx.KindInvalidArgument, "the gateway takes no site of "+id)
	}
	g.held[id] = kept{value: string(v), sites: slices.Clone(sites)}
	return nil
}

func (g *gateway) Delete(_ context.Context, id string) error {
	if g.refuse {
		return errors.New("the gateway did not answer")
	}
	g.deletes = append(g.deletes, id)
	delete(g.held, id)
	return nil
}

func (g *gateway) Held(context.Context) ([]string, error) {
	return slices.Sorted(maps.Keys(g.held)), nil
}

// withGateway is a hub over a database of its own whose secrets keep
// their HTTP values in g too.
func withGateway(t *testing.T, g *gateway, opts ...secret.Option) (secret.Service, *keyring) {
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
	opts = append([]secret.Option{secret.WithGateway(g)}, opts...)
	secrets, err := secret.NewService(sqlite.New(db), k, permissions, messages, nil, reservedName, opts...)
	require.NoError(t, err)
	return secrets, k
}

// github adds an HTTP secret for api.github.com and gives it to bots.
func github(t *testing.T, secrets secret.Service, bots ...string) secret.Secret {
	t.Helper()
	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})
	require.NoError(t, err)
	for _, bot := range bots {
		require.NoError(t, secrets.Give(t.Context(), added.ID, bot, ""))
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
	require.NoError(t, secrets.Give(t.Context(), added.ID, "ann", ""))
	require.NoError(t, secrets.Give(t.Context(), added.ID, "bob", "API_KEY"))

	assert.Equal(t, map[string]kept{
		secret.GatewayName(added.ID, "ann"): {value: value, sites: []string{"api.github.com"}},
		secret.GatewayName(added.ID, "bob"): {value: value, sites: []string{"api.github.com"}},
	}, g.held)
	assert.NotEqual(t, secret.GatewayName(added.ID, "ann"), secret.GatewayName(added.ID, "bob"))
}

func TestGive_KeepsNoModelKeyOrOtherSecretInTheGateway(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)

	model, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: value})
	require.NoError(t, err)
	other, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Database", Kind: secret.KindOther, Value: value})
	require.NoError(t, err)
	require.NoError(t, secrets.Give(t.Context(), model.ID, "ann", ""))
	require.NoError(t, secrets.Give(t.Context(), other.ID, "ann", ""))

	assert.Empty(t, g.held)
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

	err := secrets.Give(t.Context(), added.ID, "ann", "")

	require.ErrorIs(t, err, secret.ErrGateway)
	assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err))
	assert.Contains(t, err.Error(), "github for ann")
	assert.NotContains(t, err.Error(), value)
	assert.Equal(t, value, k.values["secret/github"], "the keyring keeps the value")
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
	require.NoError(t, secrets.Give(t.Context(), added.ID, "ann", ""))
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
	require.NoError(t, secrets.Give(t.Context(), gone.ID, "ann", ""))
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
	secrets, _ := withGateway(t, g, secret.WithCheck(func(_ context.Context, bot, _ string) (bool, error) {
		return bot != "bob", nil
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

// A bot whose requests go through the gateway is given the stand-in in
// its variable, and any other bot the value.
func TestEnvironment_GivesABotOnMvmdTheStandIn(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g, secret.WithStandIns(func(_ context.Context, bot string) (bool, error) {
		return bot == "bob", nil
	}))
	added := github(t, secrets)
	require.NoError(t, secrets.Give(t.Context(), added.ID, "ann", "API_KEY"))
	require.NoError(t, secrets.Give(t.Context(), added.ID, "bob", "API_KEY"))

	ann, err := secrets.Environment(t.Context(), "ann")
	require.NoError(t, err)
	bob, err := secrets.Environment(t.Context(), "bob")
	require.NoError(t, err)

	assert.Equal(t, secret.Value(value), ann["API_KEY"])
	assert.Equal(t, secret.Value(secret.StandIn(added.ID, "bob")), bob["API_KEY"])

	g.off = true
	bob, err = secrets.Environment(t.Context(), "bob")
	require.NoError(t, err)
	assert.Equal(t, secret.Value(value), bob["API_KEY"], "control: with no gateway ready the bot is given the value")
}
