package message_test

import (
	"fmt"
	"sync"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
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

// act is what the bot whose task in hand is task sends.
func (h *hub) act(t *testing.T, task message.Message, kind message.Kind, to, body, repliedTo string) (message.Message, error) {
	t.Helper()
	return h.Send(t.Context(), message.Draft{
		Kind: kind, Sender: task.Recipient, Recipient: to, Body: body, RepliedTo: repliedTo, Task: task.ID,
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

func TestExchanged_HoldsTheMailEachWayAndWhatWasSentReadsAsRead(t *testing.T) {
	h := team(t)
	sent, err := h.post(t, message.KindMail, participant.OwnerID, "mira", "read this", "")
	require.NoError(t, err)
	_, err = h.post(t, message.KindChat, participant.OwnerID, "mira", "a chat", "")
	require.NoError(t, err)

	mine, err := h.Exchanged(t.Context(), participant.OwnerID)
	require.NoError(t, err)
	theirs, err := h.Exchanged(t.Context(), "mira")
	require.NoError(t, err)

	require.Len(t, mine, 1, "a chat is no mail")
	assert.Equal(t, sent.ID, mine[0].ID)
	assert.True(t, mine[0].Read, "what the owner sent is the recipient's to read")
	require.Len(t, theirs, 1)
	assert.False(t, theirs[0].Read)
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

func TestSend_ABotSendsInTheChainOfItsTaskOneDeeper(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	asked, err := h.ask(t, "mira", "ask noor")
	require.NoError(t, err)
	assert.Equal(t, asked.ID, asked.Chain)
	assert.Zero(t, asked.Depth)
	question, err := h.act(t, asked, message.KindMail, "noor", "what is it", "")
	require.NoError(t, err)
	answering, err := h.ask(t, "noor", "answer mira")
	require.NoError(t, err)

	reply, err := h.act(t, answering, message.KindChat, "mira", "it is this", question.ID)
	require.NoError(t, err)

	assert.Equal(t, asked.ID, question.Chain)
	assert.Equal(t, 1, question.Depth)
	assert.Equal(t, message.StateSent, reply.State, "the one reply")
	assert.Equal(t, answering.ID, reply.Chain, "a reply is in the chain of the task it is sent from")
	assert.Equal(t, 1, reply.Depth)
	second, err := h.act(t, answering, message.KindChat, "mira", "and more", question.ID)
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, second.State, "one reply only")
	_, err = h.act(t, answering, message.KindMail, "mira", "a reply to nothing", reply.ID)
	assert.ErrorIs(t, err, message.ErrUnknown)
}

func TestSend_ABotSendsOnlyFromTheTaskItHasInHand(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	h.grant(t, "noor", permission.ActionMailSend, "mira")
	draft := func(from, task string) message.Draft {
		return message.Draft{Kind: message.KindMail, Sender: from, Recipient: "noor", Body: "hi", Task: task}
	}
	_, err := h.Send(t.Context(), draft("mira", ""))
	require.ErrorIs(t, err, message.ErrNoTask, "a bot with no task")
	first, err := h.ask(t, "mira", "one")
	require.NoError(t, err)
	second, err := h.ask(t, "mira", "two")
	require.NoError(t, err)
	mail, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: participant.OwnerID, Recipient: "noor", Body: "read this",
	})
	require.NoError(t, err)

	for name, d := range map[string]message.Draft{
		"no task named":      draft("mira", ""),
		"a task not in hand": draft("mira", second.ID),
		"another bot's task": {Kind: message.KindMail, Sender: "noor", Recipient: "mira", Body: "hi", Task: first.ID},
		"no task of the hub": draft("mira", "unknown"),
		"a reply with no task": {
			Kind: message.KindMail, Sender: "noor", Recipient: participant.OwnerID, Body: "ok", RepliedTo: mail.ID,
		},
	} {
		_, err := h.Send(t.Context(), d)
		assert.ErrorIs(t, err, message.ErrNoTask, name)
	}
	_, err = h.Send(t.Context(), draft("mira", first.ID))
	require.NoError(t, err)

	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, ""))
	h.deliver(t)
	_, err = h.Send(t.Context(), draft("mira", first.ID))
	assert.ErrorIs(t, err, message.ErrNoTask, "an ended task")
	_, err = h.Send(t.Context(), draft("mira", second.ID))
	assert.NoError(t, err, "the next task in hand")
	assert.Empty(t, h.inbox(t, participant.OwnerID), "nothing refused was kept")
}

func TestSend_WakesNoDeeperAndNoOftenerThanTheChainAllows(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 2})
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)

	_, err = h.act(t, start, message.KindChat, "noor", "second wake", "")
	require.NoError(t, err)
	_, err = h.act(t, start, message.KindChat, "noor", "third wake", "")
	assert.ErrorIs(t, err, message.ErrDenied)

	// The owner's wake of mira is depth 1, so mira's of noor is 2.
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 1, Wakes: 32})
	_, err = h.act(t, start, message.KindChat, "noor", "too deep", "")
	assert.ErrorIs(t, err, message.ErrDenied)

	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 2, Wakes: 32})
	_, err = h.act(t, start, message.KindChat, "noor", "deep enough", "")
	assert.NoError(t, err)
}

func TestSend_CountsEveryMailAgainstTheHour(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionMailSend, "noor")
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 3, WakeDepth: 8, Wakes: 32})
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = h.act(t, start, message.KindMail, "noor", fmt.Sprint(i), "")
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
	asked, err := h.act(t, started, message.KindChat, "noor", "what is it", "")
	require.NoError(t, err)
	_, err = h.act(t, started, message.KindMail, "noor", "a mail", "")
	require.NoError(t, err)
	_, err = h.act(t, asked, message.KindChat, "mira", "it is this", asked.ID)
	require.NoError(t, err)
	held, err := h.act(t, asked, message.KindChat, "mira", "and more", asked.ID)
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
