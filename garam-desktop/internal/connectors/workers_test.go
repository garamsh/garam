package connectors_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/connectors"
	"github.com/garamsh/garam/garam-desktop/internal/connectors/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

func forWorkers(t *testing.T, h hub, bot string) []string {
	t.Helper()
	granted, err := h.connectors.GrantedToWorkers(t.Context(), bot)
	require.NoError(t, err)
	ids := []string{}
	for _, c := range granted {
		ids = append(ids, c.ID)
	}
	return ids
}

func addGiven(t *testing.T, h hub) string {
	t.Helper()
	added, err := h.connectors.Add(t.Context(), connectors.NewConnector{Name: "Notes", ServerURL: "https://example.com/mcp"})
	require.NoError(t, err)
	require.NoError(t, h.connectors.Give(t.Context(), added.ID, "ann"))
	return added.ID
}

func TestForWorkers_IsOnAtFirstAndOffKeepsTheConnectorFromWorkers(t *testing.T) {
	h, path := seeded(t)
	id := addGiven(t, h)
	assert.Equal(t, []string{id}, forWorkers(t, h, "ann"))

	require.NoError(t, h.connectors.SetForWorkers(t.Context(), id, "ann", false))

	again := open(t, path, h.keyring)
	assert.Empty(t, forWorkers(t, again, "ann"))
	listed, err := again.connectors.List(t.Context())
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.Equal(t, []string{"ann"}, listed[0].KeptFromWorkers)

	require.NoError(t, again.connectors.SetForWorkers(t.Context(), id, "ann", true))
	assert.Equal(t, []string{id}, forWorkers(t, again, "ann"))
}

func TestForWorkers_StartsOnAgainAfterTheGrantWent(t *testing.T) {
	h, _ := seeded(t)
	id := addGiven(t, h)
	require.NoError(t, h.connectors.SetForWorkers(t.Context(), id, "ann", false))

	require.NoError(t, h.connectors.TakeBack(t.Context(), id, "ann"))
	assert.Empty(t, forWorkers(t, h, "ann"))
	require.ErrorIs(t, h.connectors.SetForWorkers(t.Context(), id, "ann", false), permission.ErrNotGiven)
	require.NoError(t, h.connectors.Give(t.Context(), id, "ann"))

	assert.Equal(t, []string{id}, forWorkers(t, h, "ann"))
}

// registered is connectors.Organizations of the bot ann alone, whose
// organization has connections of the names named.
type registered struct {
	named []string
	fails error
}

func (r *registered) Registered(_ context.Context, bot string) (bool, error) {
	return bot == "ann", nil
}

func (r *registered) ConnectionNames(context.Context, string) ([]string, error) {
	return r.named, r.fails
}

func TestSetConnectionForWorkers_RefusesWhatIsNoConnectionOfTheBotsOrganization(t *testing.T) {
	h, _ := seeded(t)
	org := &registered{named: []string{"mail"}}
	_, err := h.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.ErrorIs(t, err, connectors.ErrNoOrganization, "where no organization is told of")
	s := connectors.WithOrganizations(h.connectors, org)

	_, err = s.ConnectionsKeptFromWorkers(t.Context(), "bob")
	require.ErrorIs(t, err, connectors.ErrNoOrganization)
	require.ErrorIs(t, s.SetConnectionForWorkers(t.Context(), "mail", "bob", false), connectors.ErrNoOrganization)
	require.ErrorIs(t, s.SetConnectionForWorkers(t.Context(), "mial", "ann", false), connectors.ErrNoConnection)
	org.fails = errors.New("garam does not answer")
	require.ErrorIs(t, s.SetConnectionForWorkers(t.Context(), "mail", "ann", false), org.fails)

	off, err := s.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, off)
}

// afterRead runs then once the grants were read, before their answer is
// used: a take-back between the two reads of GrantedToWorkers.
type afterRead struct {
	connectors.Grants
	then func()
	deny bool
}

func (g *afterRead) Principals(ctx context.Context, a permission.Action, resource string) ([]string, error) {
	bots, err := g.Grants.Principals(ctx, a, resource)
	if g.then != nil {
		g.then()
	}
	return bots, err
}

func (g *afterRead) Check(
	ctx context.Context, principal string, a permission.Action, resource string, about permission.About,
) (permission.Answer, error) {
	if g.deny {
		return permission.AnswerDeny, nil
	}
	return g.Grants.Check(ctx, principal, a, resource, about)
}

func TestGrantedToWorkers_ReadsTheSwitchFirstAndAsksTheCheck(t *testing.T) {
	h, path := seeded(t)
	id := addGiven(t, h)
	db, err := store.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	grants := &afterRead{Grants: h.permissions, deny: true}
	s := connectors.NewService(sqlite.New(db), h.keyring, grants, h.messages, h.client, h.authorizer)
	granted, err := s.GrantedToWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, granted, "the bot's calls are refused")

	grants.deny = false
	require.NoError(t, s.SetForWorkers(t.Context(), id, "ann", false))
	grants.then = func() {
		require.NoError(t, h.permissions.Revoke(t.Context(),
			permission.Grant{Principal: "ann", Action: permission.ActionToolCall, Resource: id}))
	}
	granted, err = s.GrantedToWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, granted)
}

func TestForWorkers_AConnectionOfTheOrganizationHasTheSameSwitch(t *testing.T) {
	h, path := seeded(t)
	// A personal connector of the same name is another thing.
	id := addGiven(t, h)
	org := &registered{named: []string{id}}
	h.connectors = connectors.WithOrganizations(h.connectors, org)
	off, err := h.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, off)

	require.NoError(t, h.connectors.SetConnectionForWorkers(t.Context(), id, "ann", false))
	require.NoError(t, h.connectors.TakeBack(t.Context(), id, "ann"))

	again := open(t, path, h.keyring)
	again.connectors = connectors.WithOrganizations(again.connectors, org)
	off, err = again.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Equal(t, []string{id}, off)

	require.NoError(t, again.connectors.SetConnectionForWorkers(t.Context(), id, "ann", true))
	off, err = again.connectors.ConnectionsKeptFromWorkers(t.Context(), "ann")
	require.NoError(t, err)
	assert.Empty(t, off)
}
