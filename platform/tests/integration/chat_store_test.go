package integration_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/platform/internal/chat"
	chatpg "github.com/garamsh/garam/platform/internal/chat/postgres"
)

// TestChatStore_ConversationsAndUnreadHoldAgainstTheSchema holds
// ADR-0274 against the schema: a direct chat is the two participants'
// alone, a group's is its members', unread counts what others said after
// the reader's mark, and one organization's participants, groups and
// messages are none of another's.
func TestChatStore_ConversationsAndUnreadHoldAgainstTheSchema(t *testing.T) {
	ctx := context.Background()
	w := newRegistrationWorld(t, "chatflow")
	store := chatpg.New(w.pool)
	ada, bob := w.owner.String(), w.sender.String()
	stranger := grnOf("user", "stranger").String()
	group := grnOf("group", "release").String()
	bot := grnOf("bot", "reviewer").String()
	other := grnOf("org", "someone-else")

	_, err := w.pool.Exec(ctx, `INSERT INTO groups (grn, org_grn, name, created_at, updated_at) VALUES ($1, $2, 'release', now(), now())`, group, w.org.String())
	require.NoError(t, err)
	_, err = w.pool.Exec(ctx, `INSERT INTO group_members (group_grn, member_grn) VALUES ($1, $2)`, group, ada)
	require.NoError(t, err)
	_, err = w.pool.Exec(ctx, `INSERT INTO registered_bots (grn, org_grn, owner_grn, name, state, started_by, runs_on, isolation, soul, soul_version) VALUES ($1, $2, $3, 'Reviewer', 'active', 'owner', 'member_pc', 'on_this_pc', 'Reads.', 1)`, bot, w.org.String(), ada)
	require.NoError(t, err)

	for who, want := range map[string]bool{ada: true, bob: true, bot: true, stranger: false, group: false} {
		ok, err := store.Participant(ctx, w.org, who)
		require.NoError(t, err)
		assert.Equal(t, want, ok, who)
	}
	ok, err := store.Participant(ctx, other, ada)
	require.NoError(t, err)
	assert.False(t, ok, "another organization holds none of this one's participants")
	ok, err = store.InGroup(ctx, w.org, group, ada)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = store.InGroup(ctx, w.org, group, bob)
	require.NoError(t, err)
	assert.False(t, ok, "not a member of the group")
	ok, err = store.InGroup(ctx, other, group, ada)
	require.NoError(t, err)
	assert.False(t, ok, "another organization holds none of this one's groups")

	first, err := store.Post(ctx, w.org, bob, false, chat.Draft{To: ada, Body: "ship it"})
	require.NoError(t, err)
	_, err = store.Post(ctx, w.org, bob, false, chat.Draft{To: ada, Body: "now"})
	require.NoError(t, err)
	reply, err := store.Post(ctx, w.org, ada, false, chat.Draft{To: bob, Body: "yes", RepliedTo: first.ID})
	require.NoError(t, err)
	assert.Equal(t, first.ID, reply.RepliedTo)
	_, err = store.Post(ctx, w.org, ada, true, chat.Draft{To: group, Body: "at five"})
	require.NoError(t, err)
	_, err = store.Post(ctx, w.org, ada, false, chat.Draft{To: bot, Body: "review it"})
	require.NoError(t, err)

	_, err = store.Post(ctx, w.org, ada, true, chat.Draft{To: group, Body: "x", RepliedTo: first.ID})
	assert.ErrorIs(t, err, chat.ErrRepliedTo, "a group's message answers none of a direct chat")
	_, err = store.Post(ctx, w.org, ada, false, chat.Draft{To: bot, Body: "x", RepliedTo: "not-an-id"})
	assert.ErrorIs(t, err, chat.ErrRepliedTo)
	_, err = store.Post(ctx, other, ada, false, chat.Draft{To: bob, Body: "x", RepliedTo: first.ID})
	assert.Error(t, err, "another organization's post is none of this one's, and the organization must exist")

	msgs, err := store.Messages(ctx, w.org, ada, bob, false)
	require.NoError(t, err)
	require.Len(t, msgs, 3)
	assert.Equal(t, []string{"ship it", "now", "yes"}, []string{msgs[0].Body, msgs[1].Body, msgs[2].Body})
	msgs, err = store.Messages(ctx, w.org, bob, ada, false)
	require.NoError(t, err)
	assert.Len(t, msgs, 3, "the same conversation from the other side")
	msgs, err = store.Messages(ctx, w.org, bob, bot, false)
	require.NoError(t, err)
	assert.Empty(t, msgs, "a third person's chat is none of bob's")
	msgs, err = store.Messages(ctx, other, ada, bob, false)
	require.NoError(t, err)
	assert.Empty(t, msgs, "another organization reads none")

	list, err := store.Conversations(ctx, w.org, ada)
	require.NoError(t, err)
	require.Len(t, list, 3, "bob, the bot and the group")
	assert.Equal(t, bot, list[0].With, "the latest first")
	byWith := map[string]chat.Conversation{}
	for _, c := range list {
		byWith[c.With] = c
	}
	assert.Equal(t, 2, byWith[bob].Unread, "bob's two messages, not ada's own reply")
	assert.Equal(t, "yes", byWith[bob].Last.Body)
	assert.Equal(t, 0, byWith[group].Unread, "ada wrote the only group message")
	assert.True(t, byWith[group].IsGroup)

	bobs, err := store.Conversations(ctx, w.org, bob)
	require.NoError(t, err)
	require.Len(t, bobs, 1, "bob is in no group and wrote to nobody else")
	assert.Equal(t, 1, bobs[0].Unread)
	theirs, err := store.Conversations(ctx, other, ada)
	require.NoError(t, err)
	assert.Empty(t, theirs)

	require.NoError(t, store.Read(ctx, w.org, ada, bob, false))
	list, err = store.Conversations(ctx, w.org, ada)
	require.NoError(t, err)
	for _, c := range list {
		assert.Zero(t, c.Unread, c.With)
	}
	_, err = store.Post(ctx, w.org, bob, false, chat.Draft{To: ada, Body: "again"})
	require.NoError(t, err)
	list, err = store.Conversations(ctx, w.org, ada)
	require.NoError(t, err)
	assert.Equal(t, 1, map[string]chat.Conversation{list[0].With: list[0]}[bob].Unread, "only what came after the mark")
	require.NoError(t, store.Read(ctx, w.org, ada, bob, false))
	require.NoError(t, store.Read(ctx, w.org, ada, bob, false), "reading again moves nothing back")

	// An empty group is listed for its members with no last message.
	_, err = w.pool.Exec(ctx, `INSERT INTO groups (grn, org_grn, name, created_at, updated_at) VALUES ($1, $2, 'ops', now(), now())`, grnOf("group", "ops").String(), w.org.String())
	require.NoError(t, err)
	_, err = w.pool.Exec(ctx, `INSERT INTO group_members (group_grn, member_grn) VALUES ($1, $2)`, grnOf("group", "ops").String(), bob)
	require.NoError(t, err)
	bobs, err = store.Conversations(ctx, w.org, bob)
	require.NoError(t, err)
	require.Len(t, bobs, 2)
	assert.Nil(t, bobs[1].Last)
	assert.Equal(t, grnOf("group", "ops").String(), bobs[1].With)
}
