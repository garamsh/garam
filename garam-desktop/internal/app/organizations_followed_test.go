package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/organization"
	organizationsqlite "github.com/garamsh/garam/garam-desktop/internal/organization/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	participantsqlite "github.com/garamsh/garam/garam-desktop/internal/participant/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/lib/session"
)

// accountList is the account as the list of organizations reads it.
type accountList struct {
	organization.Account
	out, locked bool
	orgs        []organization.Organization
	err         error
	// during is what happens while the list is read, and bounded says
	// the last read was given a time to end by.
	during  func()
	bounded bool
}

func (l *accountList) SignedIn(context.Context) bool      { return !l.out && !l.locked }
func (l *accountList) KeyringLocked(context.Context) bool { return l.locked }
func (l *accountList) Owner(context.Context) string       { return "Ada" }

func (l *accountList) Organizations(ctx context.Context) ([]organization.Organization, error) {
	_, l.bounded = ctx.Deadline()
	if l.during != nil {
		l.during()
		l.during = nil
	}
	return l.orgs, l.err
}

// stuck refuses to end the registrations while err is set.
type stuck struct {
	ending
	err error
}

func (s *stuck) Leave(ctx context.Context, org string) error {
	if s.err != nil {
		return s.err
	}
	return s.ending.Leave(ctx, org)
}

var acmeAndGlobex = []organization.Organization{{ID: "acme", Name: "Acme"}, {ID: "globex", Name: "Globex"}}

func following(t *testing.T) (*app.OrganizationService, organization.Service, *accountList, *stuck, *forgetting) {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	people := participantsqlite.New(db)
	require.NoError(t, people.Add(t.Context(),
		participant.Participant{ID: participant.OwnerID, Kind: participant.KindPerson, Name: "Ada"}))
	signedIn := &accountList{orgs: acmeAndGlobex}
	organizations := organization.NewService(organizationsqlite.New(db), people, signedIn, time.Now)
	registrations, decisions := &stuck{}, &forgetting{}
	return app.NewOrganizationService(organizations, decisions, registrations),
		organizations, signedIn, registrations, decisions
}

func shown(t *testing.T, s *app.OrganizationService) (string, []string) {
	t.Helper()
	o, err := s.Overview(t.Context())
	require.NoError(t, err)
	ids := []string{}
	for _, j := range o.Joined {
		ids = append(ids, j.ID)
	}
	return o.Current, ids
}

func TestOrganizations_TakesOutOneTheAccountIsNoLongerIn(t *testing.T) {
	service, _, signedIn, registrations, decisions := following(t)
	current, ids := shown(t, service)
	assert.Equal(t, "acme", current)
	assert.ElementsMatch(t, []string{"acme", "globex"}, ids)

	signedIn.orgs = acmeAndGlobex[1:]
	current, ids = shown(t, service)

	assert.Equal(t, "globex", current)
	assert.Equal(t, []string{"globex"}, ids)
	assert.Equal(t, []string{"acme"}, registrations.left)
	assert.Equal(t, []string{"acme"}, decisions.forgot)
}

func TestOrganizations_KeepsEveryOneWhereTheListIsNotRead(t *testing.T) {
	service, _, signedIn, registrations, _ := following(t)
	shown(t, service)

	signedIn.orgs, signedIn.err = nil, errors.New("one page only")
	o, err := service.Overview(t.Context())

	require.NoError(t, err)
	assert.True(t, o.Unread)
	assert.Len(t, o.Joined, 2)
	assert.Empty(t, registrations.left)
}

func TestOrganizations_TakesAgainAnEndThatFailed(t *testing.T) {
	service, organizations, signedIn, registrations, _ := following(t)
	shown(t, service)

	signedIn.orgs, registrations.err = acmeAndGlobex[1:], errors.New("the daemon is down")
	_, ids := shown(t, service)
	assert.Equal(t, []string{"globex"}, ids, "it is not shown meanwhile")
	kept, err := organizations.IDs(t.Context())
	require.NoError(t, err)
	assert.Len(t, kept, 2)

	registrations.err = nil
	shown(t, service)
	assert.Equal(t, []string{"acme"}, registrations.left)
}

func TestOrganizations_ListsNoneSignedOutAndKeepsThemWithALockedKeyring(t *testing.T) {
	service, _, signedIn, registrations, _ := following(t)
	shown(t, service)

	signedIn.locked = true
	_, ids := shown(t, service)
	assert.Len(t, ids, 2)

	signedIn.locked, signedIn.out = false, true
	current, ids := shown(t, service)
	assert.Empty(t, current)
	assert.Empty(t, ids)
	assert.Empty(t, registrations.left, "signing out cuts no bot off")
}

func TestOrganizations_ShowsNoneOfAnotherAccountsBeforeTheListIsRead(t *testing.T) {
	service, organizations, signedIn, _, _ := following(t)
	shown(t, service)
	client := account.New(session.New(account.App, "http://127.0.0.1:1", t.TempDir()+"/session.json", nil))
	accounts := app.WithOrganizationList(
		app.NewAccountService(client, app.NewNotifyGate(nil, nil), nil, &forgetting{}), organizations)

	_, err := accounts.SignOut(t.Context())
	require.NoError(t, err)
	signedIn.err = errors.New("unreachable")
	current, ids := shown(t, service)

	assert.Empty(t, current)
	assert.Empty(t, ids)
}

func TestOrganizations_DropsAReadThatTheAccountChangedDuring(t *testing.T) {
	service, organizations, signedIn, _, _ := following(t)
	shown(t, service)
	signedIn.during = func() { require.NoError(t, organizations.Unconfirm(t.Context())) }

	current, ids := shown(t, service)

	assert.Empty(t, current)
	assert.Empty(t, ids, "what was read is the account before's")
	_, ids = shown(t, service)
	assert.Len(t, ids, 2, "the next read is the account's now")
}

func TestOrganizations_GivesTheListReadATimeToEndBy(t *testing.T) {
	service, _, signedIn, _, _ := following(t)

	shown(t, service)

	assert.True(t, signedIn.bounded)
}
