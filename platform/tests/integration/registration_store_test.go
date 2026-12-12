package integration_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/platform/internal/org"
	orgpg "github.com/garamsh/garam/platform/internal/org/postgres"
	"github.com/garamsh/garam/platform/internal/registration"
	registrationpg "github.com/garamsh/garam/platform/internal/registration/postgres"
	"github.com/garamsh/garam/platform/internal/user"
	userpg "github.com/garamsh/garam/platform/internal/user/postgres"
)

// TestRegistrationStore_RegistersMailsAndEnds holds #2501 against the
// schema: a replaced set keeps the GRN of a bot held and drops the
// others with their mail, mail goes to the owner's desktop alone, a
// reply reaches the sender, and a person who leaves the organization
// takes the registrations with them.
func TestRegistrationStore_RegistersMailsAndEnds(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	users, orgs, store := userpg.New(p), orgpg.New(p), registrationpg.New(p)

	owner, sender, org1 := grnOf("user", "reg-owner"), grnOf("user", "reg-sender"), grnOf("org", "regorg")
	require.NoError(t, users.Create(ctx, user.New(owner, "Ada")))
	require.NoError(t, users.Create(ctx, user.New(sender, "Bob")))
	require.NoError(t, orgs.CreateOrg(ctx, org.NewOrganization(org1, "regorg")))
	require.NoError(t, orgs.AddMember(ctx, org.NewMembership(org1, owner, org.RoleMember)))
	require.NoError(t, orgs.AddMember(ctx, org.NewMembership(org1, sender, org.RoleMember)))

	rep := registration.Entry{LocalID: "assistant", Name: "Assistant", Kind: registration.KindRepresentative}
	rev := registration.Entry{LocalID: "reviewer", Name: "Reviewer", Kind: registration.KindRegistered}
	bots, err := store.Replace(ctx, org1, owner, "pc-1", []registration.Entry{rep, rev})
	require.NoError(t, err)
	require.Len(t, bots, 2)
	assert.Equal(t, "Ada", bots[0].OwnerName)

	again, err := store.Replace(ctx, org1, owner, "pc-1", []registration.Entry{{LocalID: "assistant", Name: "Renamed", Kind: registration.KindRepresentative}})
	require.NoError(t, err)
	require.Len(t, again, 1)
	var kept registration.Bot
	for _, b := range bots {
		if b.LocalID == "assistant" {
			kept = b
		}
	}
	assert.Equal(t, kept.GRN, again[0].GRN, "a bot held keeps its GRN")
	assert.Equal(t, "Renamed", again[0].Name)

	m, err := store.Send(ctx, kept.GRN, sender, "hello")
	require.NoError(t, err)
	waiting, err := store.Waiting(ctx, owner, "pc-1", registration.MaxMail)
	require.NoError(t, err)
	require.Len(t, waiting, 1)
	other, err := store.Waiting(ctx, owner, "pc-2", registration.MaxMail)
	require.NoError(t, err)
	assert.Empty(t, other, "another desktop is not given the mail")
	_, err = store.Reply(ctx, sender, "pc-1", m.ID, "mine?")
	assert.True(t, errorx.IsKind(err, errorx.KindNotFound), "only the owner's desktop answers")

	reply, err := store.Reply(ctx, owner, "pc-1", m.ID, "hi back")
	require.NoError(t, err)
	assert.Equal(t, m.ID, reply.InReplyTo)
	replies, err := store.Replies(ctx, sender, time.Now().Add(time.Minute), registration.MaxMail)
	require.NoError(t, err)
	require.Len(t, replies, 1)
	require.NoError(t, store.Take(ctx, owner, "pc-1", m.ID))
	require.NoError(t, store.Take(ctx, owner, "pc-1", m.ID), "taking twice changes nothing")
	waiting, err = store.Waiting(ctx, owner, "pc-1", registration.MaxMail)
	require.NoError(t, err)
	assert.Empty(t, waiting)

	_, err = store.Send(ctx, registration.NewBotGRN(org1, "reg-missing"), sender, "x")
	assert.True(t, errorx.IsKind(err, errorx.KindNotFound))

	require.NoError(t, orgs.RemoveMember(ctx, org1, owner, org.RoleMember))
	listed, err := store.ListByOrg(ctx, org1)
	require.NoError(t, err)
	assert.Empty(t, listed, "leaving the organization takes the registrations")
	require.NoError(t, store.End(ctx, org1, owner, "pc-1"), "ending what is not held changes nothing")
}

// TestRegistrationStore_HoldsItsLimits holds what keeps one member from
// filling the tables: a member's eleventh desktop, a mailbox past what
// a desktop may leave untaken, a second reply to one piece of mail,
// mail after the registration ended, mail of a sender who left, and
// replies read in pages.
func TestRegistrationStore_HoldsItsLimits(t *testing.T) {
	ctx := context.Background()
	p := pool(t)
	users, orgs, store := userpg.New(p), orgpg.New(p), registrationpg.New(p)
	owner, sender, o := grnOf("user", "lim-owner"), grnOf("user", "lim-sender"), grnOf("org", "limorg")
	require.NoError(t, users.Create(ctx, user.New(owner, "Ada")))
	require.NoError(t, users.Create(ctx, user.New(sender, "Bob")))
	require.NoError(t, orgs.CreateOrg(ctx, org.NewOrganization(o, "limorg")))
	require.NoError(t, orgs.AddMember(ctx, org.NewMembership(o, owner, org.RoleMember)))
	require.NoError(t, orgs.AddMember(ctx, org.NewMembership(o, sender, org.RoleMember)))
	rep := []registration.Entry{{LocalID: "a", Name: "A", Kind: registration.KindRepresentative}}

	for i := 0; i < registration.MaxDesktops; i++ {
		_, err := store.Replace(ctx, o, owner, "pc-"+strconv.Itoa(i), rep)
		require.NoError(t, err)
	}
	_, err := store.Replace(ctx, o, owner, "pc-extra", rep)
	assert.ErrorIs(t, err, registration.ErrTooManyDesktops)
	_, err = store.Replace(ctx, o, owner, "pc-0", rep)
	assert.NoError(t, err, "a desktop held may register again at the limit")
	for i := 1; i < registration.MaxDesktops; i++ {
		require.NoError(t, store.End(ctx, o, owner, "pc-"+strconv.Itoa(i)))
	}

	bots, err := store.Replace(ctx, o, owner, "pc-0", rep)
	require.NoError(t, err)
	bot := bots[0].GRN
	var first registration.Mail
	for i := 0; i < registration.MaxWaiting; i++ {
		m, err := store.Send(ctx, bot, sender, "m"+strconv.Itoa(i))
		require.NoError(t, err)
		if i == 0 {
			first = m
		}
	}
	_, err = store.Send(ctx, bot, sender, "one too many")
	assert.ErrorIs(t, err, registration.ErrMailboxFull)
	require.NoError(t, store.Take(ctx, owner, "pc-0", first.ID))
	_, err = store.Send(ctx, bot, sender, "room again")
	assert.NoError(t, err, "taking mail makes room")

	_, err = store.Reply(ctx, owner, "pc-0", first.ID, "one")
	require.NoError(t, err)
	_, err = store.Reply(ctx, owner, "pc-0", first.ID, "two")
	assert.ErrorIs(t, err, registration.ErrAnswered, "mail is answered once")

	newest, err := store.Replies(ctx, sender, time.Now().Add(time.Minute), 1)
	require.NoError(t, err)
	require.Len(t, newest, 1)
	older, err := store.Replies(ctx, sender, newest[0].CreatedAt, registration.MaxMail)
	require.NoError(t, err)
	assert.Empty(t, older, "a page before the oldest reply holds none")

	require.NoError(t, orgs.RemoveMember(ctx, o, sender, org.RoleMember))
	waiting, err := store.Waiting(ctx, owner, "pc-0", registration.MaxMail)
	require.NoError(t, err)
	assert.Empty(t, waiting, "mail of a sender who left is not delivered")
	_, err = store.Reply(ctx, owner, "pc-0", first.ID, "late")
	assert.True(t, errorx.IsKind(err, errorx.KindNotFound) || errorx.IsKind(err, errorx.KindAlreadyExists))

	require.NoError(t, store.End(ctx, o, owner, "pc-0"))
	_, err = store.Send(ctx, bot, owner, "after the end")
	assert.ErrorIs(t, err, registration.ErrBotNotFound, "mail to a bot whose registration ended")
}
