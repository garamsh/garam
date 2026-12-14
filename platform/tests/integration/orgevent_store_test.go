package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/platform/internal/org"
	"github.com/garamsh/garam/platform/internal/orgevent"
	orgeventpg "github.com/garamsh/garam/platform/internal/orgevent/postgres"
	"github.com/garamsh/garam/platform/internal/user"
)

// TestOrgEventStore_EventsAndMailHoldAgainstTheSchema holds ADR-0282
// against the schema: the events are read off the tables that hold them,
// newest first and a page at a time; a mail reaches the members the
// organization has when it is sent and no member who joins later; and one
// organization's events and mail are none of another's.
func TestOrgEventStore_EventsAndMailHoldAgainstTheSchema(t *testing.T) {
	ctx := context.Background()
	w := newRegistrationWorld(t, "orgevent")
	store := orgeventpg.New(w.pool)

	b, err := w.store.Request(ctx, w.org, w.owner, offer)
	require.NoError(t, err)
	_, err = w.store.Approve(ctx, b.GRN, 1)
	require.NoError(t, err)
	require.NoError(t, w.store.End(ctx, b.GRN))

	sent, err := store.SendMail(ctx, w.org, w.owner, "Freeze", "Nothing ships on Friday.")
	require.NoError(t, err)
	assert.Equal(t, 2, sent.Recipients, "the two members the organization has")
	assert.Equal(t, "Freeze", sent.Subject)

	events, err := store.Events(ctx, w.org, time.Now().Add(time.Minute), 100)
	require.NoError(t, err)
	kinds := map[orgevent.Kind]int{}
	for i, e := range events {
		kinds[e.Kind]++
		if i > 0 {
			assert.False(t, e.At.After(events[i-1].At), "newest first")
		}
	}
	assert.Equal(t, 2, kinds[orgevent.MemberJoined], "each member who came in without an invitation")
	assert.Equal(t, 1, kinds[orgevent.BotRegistered])
	assert.Equal(t, 1, kinds[orgevent.BotEnded])
	assert.Equal(t, 1, kinds[orgevent.MailSent])

	page, err := store.Events(ctx, w.org, time.Now().Add(time.Minute), 2)
	require.NoError(t, err)
	require.Len(t, page, 2)
	older, err := store.Events(ctx, w.org, page[1].At, 100)
	require.NoError(t, err)
	for _, e := range older {
		assert.True(t, e.At.Before(page[1].At), "an older page holds only what is older than its cursor")
	}

	late := grnOf("user", "orgevent-late")
	require.NoError(t, w.users.Create(ctx, user.New(late, "Late")))
	require.NoError(t, w.orgs.AddMember(ctx, org.NewMembership(w.org, late, org.RoleMember)))
	got, err := store.MailOf(ctx, late, time.Now().Add(time.Minute), 100)
	require.NoError(t, err)
	assert.Empty(t, got, "a member who joins later reads nothing sent before")
	mine, err := store.MailOf(ctx, w.sender, time.Now().Add(time.Minute), 100)
	require.NoError(t, err)
	require.Len(t, mine, 1)
	assert.Equal(t, "Nothing ships on Friday.", mine[0].Body)
	assert.Equal(t, "orgevent", mine[0].OrgName)

	other := newRegistrationWorld(t, "orgother")
	_, err = other.store.Request(ctx, other.org, other.owner, offer)
	require.NoError(t, err)
	foreign, err := store.Events(ctx, other.org, time.Now().Add(time.Minute), 100)
	require.NoError(t, err)
	for _, e := range foreign {
		assert.NotEqual(t, orgevent.MailSent, e.Kind, "another organization sees none of this one's mail")
		assert.NotEqual(t, orgevent.BotRegistered, e.Kind)
	}
	theirs, err := store.MailOf(ctx, other.owner, time.Now().Add(time.Minute), 100)
	require.NoError(t, err)
	assert.Empty(t, theirs)
}
