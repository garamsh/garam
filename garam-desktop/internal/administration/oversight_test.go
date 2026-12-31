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

// oversight is the account's side of registrations and invitations: it
// answers what a test sets and records what it was asked.
type oversight struct {
	registrations []administration.Registration
	invitations   []administration.Invitation
	failure       error
	calls         []string
}

func (o *oversight) Registrations(context.Context, string) ([]administration.Registration, error) {
	return o.registrations, o.failure
}

func (o *oversight) Registration(_ context.Context, _, slug string) (administration.Registration, error) {
	return administration.Registration{Slug: slug, Soul: "be kind", SoulVersion: 3}, o.failure
}

func (o *oversight) ApproveBot(_ context.Context, _, slug string, version int) (administration.Registration, error) {
	o.calls = append(o.calls, "approve "+slug+" "+strconv.Itoa(version))
	return administration.Registration{Slug: slug, State: "active"}, o.failure
}

func (o *oversight) EndRegistration(_ context.Context, _, slug string) error {
	o.calls = append(o.calls, "end "+slug)
	return o.failure
}

func (o *oversight) Invitations(context.Context, string) ([]administration.Invitation, error) {
	return o.invitations, o.failure
}

func at(minutes int) time.Time { return time.Date(2026, 12, 13, 9, minutes, 0, 0, time.UTC) }

func TestOversight_SignedOutReadsNothing(t *testing.T) {
	s := administration.NewService(&account{})
	ctx := t.Context()

	_, err := s.Registrations(ctx, "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	_, err = s.Invitations(ctx, "acme")
	assert.ErrorIs(t, err, administration.ErrSignedOut)
	assert.ErrorIs(t, s.EndRegistration(ctx, "acme", "painter"), administration.ErrSignedOut)
}

func TestOversight_ListsAreNewestFirst(t *testing.T) {
	a := &account{signedIn: true}
	a.registrations = []administration.Registration{{Slug: "old", CreatedAt: at(1)}, {Slug: "new", CreatedAt: at(9)}}
	a.invitations = []administration.Invitation{{ID: "old", CreatedAt: at(1)}, {ID: "new", CreatedAt: at(9)}}
	s := administration.NewService(a)

	registrations, err := s.Registrations(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "new", registrations[0].Slug)
	invitations, err := s.Invitations(t.Context(), "acme")
	require.NoError(t, err)
	assert.Equal(t, "new", invitations[0].ID)
}

func TestOversight_AnswersTheOrganizationsRefusalAndNoPartialList(t *testing.T) {
	refused := errors.New("refused")
	a := &account{signedIn: true}
	a.failure = refused
	a.registrations = []administration.Registration{{Slug: "painter", State: "active"}}
	s := administration.NewService(a)

	registrations, err := s.Registrations(t.Context(), "acme")
	assert.ErrorIs(t, err, refused)
	assert.Nil(t, registrations)
	assert.ErrorIs(t, s.EndRegistration(t.Context(), "acme", "painter"), refused)
}

func TestOversight_PassesWhatTheAdministratorDecidedOn(t *testing.T) {
	a := &account{signedIn: true}
	s := administration.NewService(a)
	ctx := t.Context()

	approved, err := s.ApproveBot(ctx, "acme", "painter", 3)
	require.NoError(t, err)
	require.NoError(t, s.EndRegistration(ctx, "acme", "painter"))

	assert.Equal(t, "active", approved.State)
	assert.Equal(t, []string{"approve painter 3", "end painter"}, a.calls)
}
