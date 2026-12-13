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
func withGateway(t *testing.T, g *gateway) (secret.Service, *keyring) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	participants := participant.NewService(participantsqlite.New(db), bots{})
	require.NoError(t, participants.EnsureOwner(t.Context(), "Ada"))
	permissions := permission.NewService(permissionsqlite.New(db), participants, messagesqlite.New(db), time.Now)
	messages := message.NewService(messagesqlite.New(db), participants, permissions, daemon{}, time.Now)
	k := &keyring{values: map[string]string{}}
	return secret.NewService(sqlite.New(db), k, permissions, messages, nil, reservedName, secret.WithGateway(g)), k
}

func TestAdd_KeepsAnHTTPSecretInTheGatewayToo(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)

	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})

	require.NoError(t, err)
	assert.Equal(t, map[string]kept{added.ID: {value: value, sites: []string{"api.github.com"}}}, g.held)
}

func TestAdd_KeepsNoModelKeyOrOtherSecretInTheGateway(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)

	_, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: value})
	require.NoError(t, err)
	_, err = secrets.Add(t.Context(), secret.NewSecret{Name: "Database", Kind: secret.KindOther, Value: value})
	require.NoError(t, err)

	assert.Empty(t, g.held)
}

func TestAdd_AnswersTheSecretItKeptWhereTheGatewayRefusesIt(t *testing.T) {
	g := &gateway{held: map[string]kept{}, refuse: true}
	secrets, k := withGateway(t, g)

	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})

	require.ErrorIs(t, err, secret.ErrGateway)
	assert.Equal(t, errorx.KindUnavailable, errorx.KindOf(err))
	assert.Contains(t, err.Error(), "the gateway takes no site of github")
	assert.Equal(t, "github", added.ID)
	assert.Equal(t, value, k.values["secret/github"], "the keyring keeps the value")
	listed, err := secrets.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, listed, 1)
}

func TestChange_PutsTheNewSitesWithTheValueTheKeyringHolds(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})
	require.NoError(t, err)

	_, err = secrets.Change(t.Context(), added.ID, secret.Change{Name: "GitHub", Sites: []string{"uploads.github.com"}})
	require.NoError(t, err)
	assert.Equal(t, kept{value: value, sites: []string{"uploads.github.com"}}, g.held[added.ID])

	_, err = secrets.Change(t.Context(), added.ID, secret.Change{Name: "GitHub", Value: "ghp_new", Sites: []string{"uploads.github.com"}})
	require.NoError(t, err)
	assert.Equal(t, kept{value: "ghp_new", sites: []string{"uploads.github.com"}}, g.held[added.ID])
}

func TestAddChangeAndRemove_AskNothingOfAGatewayThatIsNotReady(t *testing.T) {
	g := &gateway{held: map[string]kept{}, refuse: true, off: true}
	secrets, k := withGateway(t, g)

	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Local", Value: value, Sites: []string{"192.0.2.10"}})
	require.NoError(t, err)
	reads := k.reads
	_, err = secrets.Change(t.Context(), added.ID, secret.Change{Name: "Local", Sites: []string{"192.0.2.11"}})
	require.NoError(t, err)
	assert.Equal(t, reads, k.reads, "a change with no value reads no keyring for a gateway that is not ready")
	require.NoError(t, secrets.SyncGateway(t.Context()))
	require.NoError(t, secrets.Remove(t.Context(), added.ID))
	assert.Empty(t, g.held)
	assert.Empty(t, g.deletes)
}

func TestRemove_HasTheGatewayForgetTheSecretAfterTheHub(t *testing.T) {
	g := &gateway{held: map[string]kept{}}
	secrets, _ := withGateway(t, g)
	added, err := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})
	require.NoError(t, err)
	g.refuse = true

	err = secrets.Remove(t.Context(), added.ID)

	require.ErrorIs(t, err, secret.ErrGateway)
	listed, err := secrets.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, listed, "the hub forgets the secret though the gateway did not")

	g.refuse = false
	require.NoError(t, secrets.SyncGateway(t.Context()))
	assert.Empty(t, g.held, "bringing the gateway in step forgets it there")
}

func TestSyncGateway_PutsEveryHTTPSecretAndForgetsEveryOther(t *testing.T) {
	g := &gateway{held: map[string]kept{}, refuse: true}
	secrets, k := withGateway(t, g)
	github, _ := secrets.Add(t.Context(), secret.NewSecret{Name: "GitHub", Value: value, Sites: []string{"api.github.com"}})
	gone, _ := secrets.Add(t.Context(), secret.NewSecret{Name: "Gone", Value: value, Sites: []string{"api.example.com"}})
	_, err := secrets.Add(t.Context(), secret.NewSecret{Name: "Claude", Kind: secret.KindModel, Provider: secret.ProviderAnthropic, Value: value})
	require.NoError(t, err)
	delete(k.values, "secret/"+gone.ID)
	g.refuse = false
	g.held["stale"] = kept{value: "old", sites: []string{"old.example.com"}}
	g.held[gone.ID] = kept{value: value, sites: []string{"api.example.com"}}

	require.NoError(t, secrets.SyncGateway(t.Context()))

	assert.Equal(t, map[string]kept{github.ID: {value: value, sites: []string{"api.github.com"}}}, g.held)
	assert.Equal(t, []string{gone.ID, "stale"}, g.deletes)
}

func TestSyncGateway_GoesOnPastASecretTheGatewayRefuses(t *testing.T) {
	g := &gateway{held: map[string]kept{}, refuse: true}
	secrets, _ := withGateway(t, g)
	_, _ = secrets.Add(t.Context(), secret.NewSecret{Name: "One", Value: value, Sites: []string{"one.example.com"}})
	_, _ = secrets.Add(t.Context(), secret.NewSecret{Name: "Two", Value: value, Sites: []string{"two.example.com"}})

	err := secrets.SyncGateway(t.Context())

	require.ErrorIs(t, err, secret.ErrGateway)
	assert.Contains(t, err.Error(), "the gateway takes no site of one")
	assert.Contains(t, err.Error(), "the gateway takes no site of two")
	assert.NotContains(t, err.Error(), value)
}
