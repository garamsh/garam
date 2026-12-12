package administration_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/administration"
)

// oversight is the account's side of requests, registrations, the
// audit trail and invitations: it answers what a test sets and records
// what it was asked.
type oversight struct {
	requests      []administration.BotRequest
	registrations []administration.Registration
	access        map[string][]administration.BotAccess
	accessFailure map[string]error
	invitations   []administration.Invitation
	page          administration.AuditPage
	failure       error
	calls         []string
}

func (o *oversight) BotRequests(context.Context, string) ([]administration.BotRequest, error) {
	return o.requests, o.failure
}

func (o *oversight) RequestBot(_ context.Context, _, user, name, _ string) (administration.BotRequest, error) {
	o.calls = append(o.calls, "request "+user+" "+name)
	return administration.BotRequest{Name: name, State: "asked"}, o.failure
}

func (o *oversight) WithdrawBotRequest(_ context.Context, _, id string) (administration.BotRequest, error) {
	o.calls = append(o.calls, "withdraw "+id)
	return administration.BotRequest{ID: id, State: "withdrawn"}, o.failure
}

func (o *oversight) Registrations(context.Context, string) ([]administration.Registration, error) {
	return o.registrations, o.failure
}

func (o *oversight) Registration(_ context.Context, _, slug string) (administration.Registration, error) {
	return administration.Registration{Slug: slug, Soul: "be kind", SoulVersion: 3}, o.failure
}

func (o *oversight) InviteBot(_ context.Context, _, user, name string) (administration.Registration, error) {
	o.calls = append(o.calls, "invite "+user+" "+name)
	return administration.Registration{Name: name, State: "invited"}, o.failure
}

func (o *oversight) ApproveBot(_ context.Context, _, slug string, version int) (administration.Registration, error) {
	o.calls = append(o.calls, "approve "+slug+" "+strconv.Itoa(version))
	return administration.Registration{Slug: slug, State: "active"}, o.failure
}

func (o *oversight) EndRegistration(_ context.Context, _, slug string) error {
	o.calls = append(o.calls, "end "+slug)
	return o.failure
}

func (o *oversight) BotAccess(_ context.Context, _, slug string) ([]administration.BotAccess, error) {
	if err := o.accessFailure[slug]; err != nil {
		return nil, err
	}
	return o.access[slug], o.failure
}

func (o *oversight) Audit(_ context.Context, _, token string) (administration.AuditPage, error) {
	o.calls = append(o.calls, "audit "+token)
	return o.page, o.failure
}

func (o *oversight) Invitations(context.Context, string) ([]administration.Invitation, error) {
	return o.invitations, o.failure
}

func (o *oversight) Invite(_ context.Context, _, role string) (administration.Invited, error) {
	o.calls = append(o.calls, "invite as "+role)
	return administration.Invited{Token: "secret", Role: role}, o.failure
}

func (o *oversight) Revoke(_ context.Context, _, id string) error {
	o.calls = append(o.calls, "revoke "+id)
	return o.failure
}

func at(minutes int) time.Time { return time.Date(2026, 12, 13, 9, minutes, 0, 0, time.UTC) }

func TestOversight_SignedOutReadsNothing(t *testing.T) {
	s := administration.NewService(&account{})
	ctx := t.Context()

	_, err := s.BotRequests(ctx, "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Registrations(ctx, "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.BotAccess(ctx, "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Audit(ctx, "acme", "")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Invitations(ctx, "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Invite(ctx, "acme", "member")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	assert.ErrorIs(t, s.Revoke(ctx, "acme", "1"), administration.ErrSignedOut)
	assert.ErrorIs(t, s.EndRegistration(ctx, "acme", "painter"), administration.ErrSignedOut)
}

func TestOversight_ListsAreNewestFirst(t *testing.T) {
	a := &account{signedIn: true}
	a.requests = []administration.BotRequest{{ID: "old", CreatedAt: at(1)}, {ID: "new", CreatedAt: at(9)}}
	a.registrations = []administration.Registration{{Slug: "old", CreatedAt: at(1)}, {Slug: "new", CreatedAt: at(9)}}
	a.invitations = []administration.Invitation{{ID: "old", CreatedAt: at(1)}, {ID: "new", CreatedAt: at(9)}}
	s := administration.NewService(a)

	requests, err := s.BotRequests(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "new", requests[0].ID)
	registrations, err := s.Registrations(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "new", registrations[0].Slug)
	invitations, err := s.Invitations(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "new", invitations[0].ID)
}

func TestBotAccess_MergesTheLogOfEveryRegistrationThatWasActive(t *testing.T) {
	a := &account{signedIn: true}
	a.registrations = []administration.Registration{
		{Slug: "painter", Name: "Painter", State: "active"},
		{Slug: "scribe", Name: "Scribe", State: "ended"},
		{Slug: "offer", Name: "Offer", State: "requested"},
	}
	a.access = map[string][]administration.BotAccess{
		"painter": {{ID: "1", Bot: "painter", OpenedAt: at(5)}},
		"scribe":  {{ID: "2", Bot: "scribe", OpenedAt: at(8)}},
		"offer":   {{ID: "3", Bot: "offer", OpenedAt: at(9)}},
	}

	got, err := administration.NewService(a).BotAccess(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, got.Entries, 2, "an offer nobody accepted has no log to read")
	assert.Equal(t, "Scribe", got.Entries[0].BotName)
	assert.Equal(t, "Painter", got.Entries[1].BotName)
	assert.Empty(t, got.Unread)
}

func TestBotAccess_NamesTheRegistrationWhoseLogWasNotAnswered(t *testing.T) {
	a := &account{signedIn: true}
	a.registrations = []administration.Registration{
		{Slug: "painter", Name: "Painter", State: "active"},
		{Slug: "scribe", Name: "Scribe", State: "ended"},
	}
	a.access = map[string][]administration.BotAccess{
		"painter": {{ID: "1", Bot: "painter", OpenedAt: at(5)}},
	}
	a.accessFailure = map[string]error{"scribe": errors.New("gone")}

	got, err := administration.NewService(a).BotAccess(t.Context(), "acme")

	require.NoError(t, err)
	require.Len(t, got.Entries, 1, "the rest of the log stands")
	assert.Equal(t, "Painter", got.Entries[0].BotName)
	assert.Equal(t, []administration.UnreadBot{{Bot: "scribe", BotName: "Scribe", Reason: "gone"}}, got.Unread)
}

func TestBotAccess_IsCutAtTheLimit(t *testing.T) {
	a := &account{signedIn: true}
	a.registrations = []administration.Registration{{Slug: "painter", State: "active"}}
	entries := make([]administration.BotAccess, 0, administration.AccessLimit+5)
	for i := 0; i < administration.AccessLimit+5; i++ {
		entries = append(entries, administration.BotAccess{OpenedAt: at(0).Add(time.Duration(i) * time.Second)})
	}
	a.access = map[string][]administration.BotAccess{"painter": entries}

	got, err := administration.NewService(a).BotAccess(t.Context(), "acme")

	require.NoError(t, err)
	assert.Len(t, got.Entries, administration.AccessLimit)
	assert.True(t, got.Entries[0].OpenedAt.After(got.Entries[len(got.Entries)-1].OpenedAt))
}

func TestOversight_AnswersTheOrganizationsRefusalAndNoPartialList(t *testing.T) {
	refused := errors.New("refused")
	a := &account{signedIn: true}
	a.failure = refused
	a.registrations = []administration.Registration{{Slug: "painter", State: "active"}}
	s := administration.NewService(a)

	requests, err := s.BotRequests(t.Context(), "acme")
	assert.ErrorIs(t, err, refused)
	assert.Nil(t, requests)
	access, err := s.BotAccess(t.Context(), "acme")
	assert.ErrorIs(t, err, refused)
	assert.Empty(t, access.Entries)
	assert.ErrorIs(t, s.Revoke(t.Context(), "acme", "1"), refused)
}

func TestOversight_PassesWhatTheAdministratorDecidedOn(t *testing.T) {
	a := &account{signedIn: true}
	a.page = administration.AuditPage{Next: "more"}
	s := administration.NewService(a)
	ctx := t.Context()

	_, err := s.RequestBot(ctx, "acme", "grn:user:mina", "Translator", "soul")
	require.NoError(t, err)
	_, err = s.WithdrawBotRequest(ctx, "acme", "r1")
	require.NoError(t, err)
	_, err = s.InviteBot(ctx, "acme", "grn:user:jun", "Painter")
	require.NoError(t, err)
	approved, err := s.ApproveBot(ctx, "acme", "painter", 3)
	require.NoError(t, err)
	require.NoError(t, s.EndRegistration(ctx, "acme", "painter"))
	page, err := s.Audit(ctx, "acme", "t1")
	require.NoError(t, err)
	invited, err := s.Invite(ctx, "acme", "admin")
	require.NoError(t, err)
	require.NoError(t, s.Revoke(ctx, "acme", "i1"))

	assert.Equal(t, "active", approved.State)
	assert.Equal(t, "more", page.Next)
	assert.Equal(t, "secret", invited.Token)
	assert.Equal(t, []string{
		"request grn:user:mina Translator", "withdraw r1", "invite grn:user:jun Painter",
		"approve painter 3", "end painter", "audit t1", "invite as admin", "revoke i1",
	}, a.calls)
}
