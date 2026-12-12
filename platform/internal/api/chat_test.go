package api_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/grn"
	apigen "github.com/garamsh/garam/platform/api"
	"github.com/garamsh/garam/platform/internal/chat"
	"github.com/garamsh/garam/platform/internal/org"
	"github.com/garamsh/garam/platform/internal/policydecision"
)

// memoryChat holds what the Postgres store holds, in the same terms: a
// participant and a group belong to one organization, a message is read
// in its conversation only, and a read mark moves forward. The store's
// own contract against Postgres is held by the integration suite.
type memoryChat struct {
	participants map[grn.GRN]map[string]bool
	groups       map[grn.GRN]map[string]map[string]bool
	messages     []chatRow
	reads        map[string]int
}

type chatRow struct {
	org grn.GRN
	seq int
	chat.Message
}

func (m *memoryChat) Participant(_ context.Context, o grn.GRN, who string) (bool, error) {
	return m.participants[o][who], nil
}

func (m *memoryChat) InGroup(_ context.Context, o grn.GRN, group, member string) (bool, error) {
	return m.groups[o][group][member], nil
}

// inConversation says whether r is in the conversation of me with peer.
func inConversation(r chatRow, o grn.GRN, me, peer string, isGroup bool) bool {
	if r.org != o {
		return false
	}
	if isGroup {
		return r.ToGroup && r.Recipient == peer
	}
	return !r.ToGroup && (r.Sender == me && r.Recipient == peer || r.Sender == peer && r.Recipient == me)
}

func (m *memoryChat) Post(_ context.Context, o grn.GRN, sender string, toGroup bool, d chat.Draft) (chat.Message, error) {
	if d.RepliedTo != "" {
		found := false
		for _, r := range m.messages {
			found = found || r.ID == d.RepliedTo && inConversation(r, o, sender, d.To, toGroup)
		}
		if !found {
			return chat.Message{}, chat.ErrRepliedTo
		}
	}
	n := len(m.messages) + 1
	msg := chat.Message{
		ID: "m-" + strconv.Itoa(n), Sender: sender, Recipient: d.To, ToGroup: toGroup, Body: d.Body,
		RepliedTo: d.RepliedTo, SentAt: time.Unix(int64(n), 0).UTC(),
	}
	m.messages = append(m.messages, chatRow{org: o, seq: n, Message: msg})
	return msg, nil
}

func (m *memoryChat) key(o grn.GRN, me, peer string) string {
	return o.String() + "|" + me + "|" + peer
}

func (m *memoryChat) Conversations(_ context.Context, o grn.GRN, me string) ([]chat.Conversation, error) {
	var out []chat.Conversation
	seen := map[string]bool{}
	add := func(peer string, isGroup bool) {
		if seen[peer] {
			return
		}
		seen[peer] = true
		c := chat.Conversation{With: peer, IsGroup: isGroup}
		for _, r := range m.messages {
			if !inConversation(r, o, me, peer, isGroup) {
				continue
			}
			msg := r.Message
			c.Last = &msg
			if r.Sender != me && r.seq > m.reads[m.key(o, me, peer)] {
				c.Unread++
			}
		}
		out = append(out, c)
	}
	for g, members := range m.groups[o] {
		if members[me] {
			add(g, true)
		}
	}
	for _, r := range m.messages {
		if r.org != o || r.ToGroup {
			continue
		}
		if r.Sender == me {
			add(r.Recipient, false)
		} else if r.Recipient == me {
			add(r.Sender, false)
		}
	}
	return out, nil
}

func (m *memoryChat) Messages(_ context.Context, o grn.GRN, me, peer string, isGroup bool) ([]chat.Message, error) {
	var out []chat.Message
	for _, r := range m.messages {
		if inConversation(r, o, me, peer, isGroup) {
			out = append(out, r.Message)
		}
	}
	return out, nil
}

func (m *memoryChat) Read(_ context.Context, o grn.GRN, me, peer string, isGroup bool) error {
	for _, r := range m.messages {
		if inConversation(r, o, me, peer, isGroup) {
			m.reads[m.key(o, me, peer)] = max(m.reads[m.key(o, me, peer)], r.seq)
		}
	}
	return nil
}

type chatFixture struct {
	*registrationFixture
	store *memoryChat
	group string
}

func newChatFixture(t *testing.T) *chatFixture {
	t.Helper()
	f := newRegistrationFixture(t)
	o := orgGRNOf(f.slug)
	group := "grn:" + f.slug + "/iam/group/release"
	store := &memoryChat{
		reads: map[string]int{},
		participants: map[grn.GRN]map[string]bool{o: {
			userGRNOf("admin-sub").String(): true, userGRNOf("member-sub").String(): true,
			userGRNOf("reader-sub").String(): true, "grn:" + f.slug + "/iam/bot/ops": true,
		}},
		groups: map[grn.GRN]map[string]map[string]bool{o: {group: {
			userGRNOf("admin-sub").String(): true, userGRNOf("member-sub").String(): true,
		}}},
	}
	f.server.WithChat(store)
	for _, sub := range []string{"admin-sub", "member-sub", "reader-sub"} {
		f.allowed[permission{userGRNOf(sub), org.ActionChatRead}] = true
		f.allowed[permission{userGRNOf(sub), org.ActionChatPost}] = true
	}
	f.answers(func(q policydecision.Question) (bool, error) { return f.allowed[permission{q.Subject, q.Action}], nil })
	return &chatFixture{registrationFixture: f, store: store, group: group}
}

func (f *chatFixture) say(t *testing.T, who *http.Cookie, to, body string) apigen.ChatMessage {
	t.Helper()
	rec := f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+to+`","body":"`+body+`"}`, who)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	return decodeBody[apigen.ChatMessage](t, rec)
}

func (f *chatFixture) list(t *testing.T, who *http.Cookie) apigen.ChatList {
	t.Helper()
	rec := f.do(t, "GET", f.path("/chat"), "", who)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decodeBody[apigen.ChatList](t, rec)
}

func TestChat_AMemberTalksToAMemberAndABotAndReadsItBack(t *testing.T) {
	f := newChatFixture(t)
	admin, bot := userGRNOf("admin-sub").String(), "grn:"+f.slug+"/iam/bot/ops"

	first := f.say(t, f.member, admin, "ship it")
	assert.Equal(t, apigen.ChatMessageKindChat, first.Kind)
	assert.Equal(t, userGRNOf("member-sub").String(), first.Sender, "the sender is the caller, whoever the body says")
	assert.False(t, first.ToGroup)
	f.say(t, f.member, bot, "run the deploy")

	rec := f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+userGRNOf("member-sub").String()+`","body":"yes","repliedTo":"`+first.Id+`"}`, f.admin)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, first.Id, *decodeBody[apigen.ChatMessage](t, rec).RepliedTo)

	rec = f.do(t, "GET", f.path("/chat/messages?with="+admin), "", f.member)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := decodeBody[apigen.ChatMessageList](t, rec).Messages
	require.Len(t, got, 2)
	assert.Equal(t, []string{"ship it", "yes"}, []string{got[0].Body, got[1].Body}, "in the order they were said")

	mine := f.list(t, f.member)
	assert.Len(t, mine.Conversations, 3, "the admin, the bot and the group")
	assert.Equal(t, http.StatusOK, f.do(t, "GET", f.path("/chat/messages?with="+bot), "", f.member).Code)
}

func TestChat_UnreadCountsWhatOthersSaidUntilTheConversationIsRead(t *testing.T) {
	f := newChatFixture(t)
	member := userGRNOf("member-sub").String()
	f.say(t, f.admin, member, "one")
	f.say(t, f.admin, member, "two")
	f.say(t, f.member, userGRNOf("admin-sub").String(), "mine does not count")

	l := f.list(t, f.member)
	assert.Equal(t, 2, l.Unread)
	var with apigen.Conversation
	for _, c := range l.Conversations {
		if c.With == userGRNOf("admin-sub").String() {
			with = c
		}
	}
	assert.Equal(t, 2, with.Unread)
	assert.Equal(t, "mine does not count", with.Last.Body)

	assert.Equal(t, http.StatusNoContent, f.do(t, "POST", f.path("/chat/read?with="+with.With), "", f.member).Code)
	assert.Equal(t, 0, f.list(t, f.member).Unread)
	assert.Equal(t, 0, f.list(t, f.member).Conversations[0].Unread)

	f.say(t, f.admin, member, "three")
	assert.Equal(t, 1, f.list(t, f.member).Unread, "only what came after the mark")
	assert.Equal(t, 1, f.list(t, f.admin).Unread, "only the member's word counts for the sender of three")
}

func TestChat_AGroupIsReadAndWrittenByItsMembersOnly(t *testing.T) {
	f := newChatFixture(t)
	f.say(t, f.admin, f.group, "release at five")

	l := f.list(t, f.member)
	var group apigen.Conversation
	for _, c := range l.Conversations {
		if c.Group {
			group = c
		}
	}
	assert.Equal(t, f.group, group.With)
	assert.Equal(t, 1, group.Unread)
	assert.True(t, group.Last.ToGroup)

	assert.Equal(t, http.StatusOK, f.do(t, "GET", f.path("/chat/messages?with="+f.group), "", f.member).Code)
	assert.Equal(t, http.StatusNotFound, f.do(t, "GET", f.path("/chat/messages?with="+f.group), "", f.reader).Code, "a member outside the group reads none of it")
	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+f.group+`","body":"hi"}`, f.reader).Code)
	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", f.path("/chat/read?with="+f.group), "", f.reader).Code)
	for _, c := range f.list(t, f.reader).Conversations {
		assert.False(t, c.Group, "a group the caller is not in is not listed")
	}
}

func TestChat_ARefusedMessageIsKeptNowhereAndSaysWhy(t *testing.T) {
	f := newChatFixture(t)
	admin := userGRNOf("admin-sub").String()
	post := func(body string, who *http.Cookie) int {
		return f.do(t, "POST", f.path("/chat/messages"), body, who).Code
	}
	assert.Equal(t, http.StatusBadRequest, post(`{"to":"`+admin+`","body":""}`, f.member), "an empty body")
	assert.Equal(t, http.StatusBadRequest, post(`{"to":"`+admin+`","body":"  "}`, f.member), "a blank body")
	assert.Equal(t, http.StatusBadRequest, post(`{"to":"`+admin+`","body":"a\u0000b"}`, f.member), "a control character")
	assert.Equal(t, http.StatusBadRequest, post(`{"to":"`+userGRNOf("member-sub").String()+`","body":"me"}`, f.member), "to oneself")
	assert.Equal(t, http.StatusBadRequest, post(`{"to":"`+admin+`","body":"x","repliedTo":"m-99"}`, f.member), "an answer to no message")
	assert.Equal(t, http.StatusNotFound, post(`{"to":"grn:`+f.slug+`/iam/bot/ghost","body":"x"}`, f.member), "someone who is not here")
	assert.Equal(t, http.StatusNotFound, post(`{"to":"not a grn","body":"x"}`, f.member))
	assert.Empty(t, f.store.messages)

	long := make([]byte, chat.MaxBodyBytes+1)
	for i := range long {
		long[i] = 'a'
	}
	assert.Equal(t, http.StatusBadRequest, post(`{"to":"`+admin+`","body":"`+string(long)+`"}`, f.member), "over 32 KiB")
}

func TestChat_AnAnswerNamesAMessageOfTheSameConversationOnly(t *testing.T) {
	f := newChatFixture(t)
	other := f.say(t, f.admin, f.group, "to the group")
	rec := f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+userGRNOf("admin-sub").String()+`","body":"x","repliedTo":"`+other.Id+`"}`, f.member)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "a direct message does not answer a group's")
}

func TestChat_OnlyAMemberWithTheActionReadsAndWrites(t *testing.T) {
	f := newChatFixture(t)
	delete(f.allowed, permission{userGRNOf("reader-sub"), org.ActionChatPost})
	admin := userGRNOf("admin-sub").String()
	assert.Equal(t, http.StatusOK, f.do(t, "GET", f.path("/chat"), "", f.reader).Code)
	assert.Equal(t, http.StatusForbidden, f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+admin+`","body":"x"}`, f.reader).Code, "reading is not writing")
	assert.Equal(t, http.StatusForbidden, f.do(t, "GET", f.path("/chat"), "", f.nobody).Code, "a stranger reads none")
	assert.Equal(t, http.StatusForbidden, f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+admin+`","body":"x"}`, f.nobody).Code)
	assert.Equal(t, http.StatusUnauthorized, f.do(t, "GET", f.path("/chat"), "").Code)
}

func TestChat_AnAdministratorReadsNoConversationOfAnotherMember(t *testing.T) {
	f := newChatFixture(t)
	f.say(t, f.member, userGRNOf("reader-sub").String(), "private")
	rec := f.do(t, "GET", f.path("/chat/messages?with="+userGRNOf("member-sub").String()), "", f.admin)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, decodeBody[apigen.ChatMessageList](t, rec).Messages, "the administrator's chat with the member is theirs, not the member's with the reader")
}

// TestChat_AnotherOrganizationReadsAndWritesNothingOfThisOne holds the
// refusals between two organizations: a member of another organization
// holds every chat action there and still reads, writes and lists
// nothing of this one, and cannot name this organization's members, bots
// or groups from its own.
func TestChat_AnotherOrganizationReadsAndWritesNothingOfThisOne(t *testing.T) {
	f := newChatFixture(t)
	admin := userGRNOf("admin-sub").String()
	f.say(t, f.admin, userGRNOf("member-sub").String(), "ours")

	other := f.sessionCookieFor(t, "other-sub", "Other")
	theirs := createOrg(t, f.fixture, other, "globex")
	for _, action := range []string{org.ActionChatRead, org.ActionChatPost} {
		f.allowed[permission{userGRNOf("other-sub"), action}] = true
	}
	f.store.participants[orgGRNOf(theirs)] = map[string]bool{userGRNOf("other-sub").String(): true}
	own := "/orgs/" + theirs

	assert.Equal(t, http.StatusForbidden, f.do(t, "GET", f.path("/chat"), "", other).Code, "a non-member lists nothing here")
	assert.Equal(t, http.StatusForbidden, f.do(t, "GET", f.path("/chat/messages?with="+admin), "", other).Code)
	assert.Equal(t, http.StatusForbidden, f.do(t, "POST", f.path("/chat/messages"), `{"to":"`+admin+`","body":"x"}`, other).Code)
	assert.Equal(t, http.StatusForbidden, f.do(t, "POST", f.path("/chat/read?with="+admin), "", other).Code)

	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", own+"/chat/messages", `{"to":"`+admin+`","body":"x"}`, other).Code, "this organization's member is not theirs to write to")
	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", own+"/chat/messages", `{"to":"`+f.group+`","body":"x"}`, other).Code, "nor its group")
	assert.Equal(t, http.StatusNotFound, f.do(t, "GET", own+"/chat/messages?with="+admin, "", other).Code)
	assert.Equal(t, http.StatusNotFound, f.do(t, "POST", own+"/chat/read?with="+f.group, "", other).Code)
	rec := f.do(t, "GET", own+"/chat", "", other)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, decodeBody[apigen.ChatList](t, rec).Conversations, "their own list holds none of ours")
	assert.Len(t, f.store.messages, 1, "nothing was written through the other organization")
}
