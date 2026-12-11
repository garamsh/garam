package message_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// team is a hub with the bots mira and noor, which may message each
// other.
func team(t *testing.T) *hub {
	t.Helper()
	h := newHub(t)
	_, err := h.participants.CreateBot(t.Context(),
		participant.NewBot{Name: "noor", Role: "Writer", Harness: "claude-code"})
	require.NoError(t, err)
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 32})
	return h
}

func (h *hub) limits(t *testing.T, s permission.Settings) {
	t.Helper()
	require.NoError(t, h.permissions.SetSettings(t.Context(), s))
}

func (h *hub) grant(t *testing.T, principal string, action permission.Action, resource string) {
	t.Helper()
	require.NoError(t, h.permissions.Grant(t.Context(),
		permission.Grant{Principal: principal, Action: action, Resource: resource}))
}

func (h *hub) post(t *testing.T, kind message.Kind, from, to, body, repliedTo string) (message.Message, error) {
	t.Helper()
	return h.Send(t.Context(), message.Draft{
		Kind: kind, Sender: from, Recipient: to, Body: body, RepliedTo: repliedTo,
	})
}

func (h *hub) inbox(t *testing.T, of string) []message.Mail {
	t.Helper()
	all, err := h.Inbox(t.Context(), of)
	require.NoError(t, err)
	return all
}

func (h *hub) held(t *testing.T) []message.Message {
	t.Helper()
	all, err := h.Held(t.Context())
	require.NoError(t, err)
	return all
}

// content is what the daemon was given as the bot's task.
func (h *hub) content(t *testing.T, bot, id string) bool {
	t.Helper()
	_, err := h.Read(t.Context(), bot, id)
	return err == nil
}

func TestSend_MailWaitsInTheInboxAndWakesNobody(t *testing.T) {
	h := team(t)
	sent, err := h.post(t, message.KindMail, participant.OwnerID, "mira", "read this", "")
	require.NoError(t, err)

	h.deliver(t)

	assert.False(t, h.content(t, "mira", sent.ID))
	assert.Empty(t, h.said(t), "mail is no chat")
	require.Len(t, h.inbox(t, "mira"), 1)
	assert.False(t, h.inbox(t, "mira")[0].Read)

	assert.ErrorIs(t, h.MarkRead(t.Context(), "noor", sent.ID), message.ErrUnknown)
	require.NoError(t, h.MarkRead(t.Context(), "mira", sent.ID))
	require.Len(t, h.inbox(t, "mira"), 1)
	assert.True(t, h.inbox(t, "mira")[0].Read)
}

func TestSend_ToAGroupGoesToItsLead(t *testing.T) {
	h := team(t)
	group, err := h.participants.CreateGroup(t.Context(),
		participant.NewGroup{Name: "Crew", Lead: "mira", Members: []string{"noor"}})
	require.NoError(t, err)

	sent, err := h.post(t, message.KindMail, participant.OwnerID, group.ID, "all of you", "")

	require.NoError(t, err)
	assert.Equal(t, "mira", sent.Recipient)
	assert.Equal(t, group.ID, sent.Group)
	assert.Len(t, h.inbox(t, "mira"), 1)
	_, err = h.post(t, message.KindMail, group.ID, "mira", "from the group", "")
	assert.ErrorIs(t, err, message.ErrSender)
}

func TestSend_ReplyStaysInTheChainOneDeeper(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	asked, err := h.post(t, message.KindChat, participant.OwnerID, "mira", "ask noor", "")
	require.NoError(t, err)
	assert.Equal(t, asked.ID, asked.Chain)
	assert.Zero(t, asked.Depth)

	question, err := h.post(t, message.KindMail, "mira", "noor", "what is it", "")
	require.NoError(t, err)
	reply, err := h.post(t, message.KindChat, "noor", "mira", "it is this", question.ID)
	require.NoError(t, err)

	assert.Equal(t, asked.ID, question.Chain)
	assert.Equal(t, 1, question.Depth)
	assert.Equal(t, message.StateSent, reply.State, "the one reply")
	assert.Equal(t, asked.ID, reply.Chain)
	assert.Equal(t, 1, reply.Depth)
	second, err := h.post(t, message.KindChat, "noor", "mira", "and more", question.ID)
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, second.State, "one reply only")
	_, err = h.post(t, message.KindMail, "noor", "mira", "a reply to nothing", reply.ID)
	assert.ErrorIs(t, err, message.ErrUnknown)
}

func TestSend_WakesNoDeeperAndNoOftenerThanTheChainAllows(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 2})
	_, err := h.post(t, message.KindChat, participant.OwnerID, "mira", "start", "")
	require.NoError(t, err)

	_, err = h.post(t, message.KindChat, "mira", "noor", "second wake", "")
	require.NoError(t, err)
	_, err = h.post(t, message.KindChat, "mira", "noor", "third wake", "")
	assert.ErrorIs(t, err, message.ErrDenied)

	// The owner's wake of mira is depth 1, so mira's of noor is 2.
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 1, Wakes: 32})
	_, err = h.post(t, message.KindChat, "mira", "noor", "too deep", "")
	assert.ErrorIs(t, err, message.ErrDenied)

	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 2, Wakes: 32})
	_, err = h.post(t, message.KindChat, "mira", "noor", "deep enough", "")
	assert.NoError(t, err)
}

func TestSend_CountsEveryMailAgainstTheHour(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 3, WakeDepth: 8, Wakes: 32})
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = h.post(t, message.KindMail, "mira", "noor", fmt.Sprint(i), "")
		}()
	}
	wg.Wait()

	denied := 0
	for _, err := range errs {
		if err != nil {
			require.ErrorIs(t, err, message.ErrDenied)
			denied++
		}
	}
	assert.Equal(t, 5, denied)
	assert.Len(t, h.inbox(t, "noor"), 3)
}

func TestConversations_ShowTheChatBetweenAnyTwo(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	started, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.post(t, message.KindChat, "mira", "noor", "what is it", "")
	require.NoError(t, err)
	_, err = h.post(t, message.KindMail, "mira", "noor", "a mail", "")
	require.NoError(t, err)
	_, err = h.post(t, message.KindChat, "noor", "mira", "it is this", asked.ID)
	require.NoError(t, err)
	held, err := h.post(t, message.KindChat, "noor", "mira", "and more", asked.ID)
	require.NoError(t, err)
	require.Equal(t, message.StateHeld, held.State)

	assert.Equal(t, []string{"what is it", "it is this"}, h.between(t, "noor", "mira"))
	assert.Equal(t, h.between(t, "noor", "mira"), h.between(t, "mira", "noor"))
	assert.Equal(t, []string{"start"}, h.between(t, participant.OwnerID, "mira"))

	assert.Equal(t, [][2]string{{"noor", "it is this"}, {participant.OwnerID, started.Body}},
		h.conversations(t, "mira"))
	assert.Equal(t, [][2]string{{"mira", "it is this"}}, h.conversations(t, "noor"))
}

// between is the bodies of the chat between a and b.
func (h *hub) between(t *testing.T, a, b string) []string {
	t.Helper()
	all, err := h.Conversation(t.Context(), a, b)
	require.NoError(t, err)
	bodies := make([]string, 0, len(all))
	for _, e := range all {
		bodies = append(bodies, e.Body)
	}
	return bodies
}

// conversations is each chat of the participant as the other one and
// the last body.
func (h *hub) conversations(t *testing.T, of string) [][2]string {
	t.Helper()
	all, err := h.Conversations(t.Context(), of)
	require.NoError(t, err)
	got := make([][2]string, 0, len(all))
	for _, c := range all {
		got = append(got, [2]string{c.With, c.Last.Body})
	}
	return got
}
