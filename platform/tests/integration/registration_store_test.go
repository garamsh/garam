package integration_test

import (
	"context"
	"testing"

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
	replies, err := store.Replies(ctx, sender, registration.MaxMail)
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
