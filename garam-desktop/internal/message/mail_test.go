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

func TestSend_HoldsWhatNeedsAGrantUntilTheOwnerAnswers(t *testing.T) {
	h := team(t)
	once, err := h.post(t, message.KindChat, "mira", "noor", "may I", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, once.State)
	refused, err := h.post(t, message.KindMail, "mira", "noor", "and this", "")
	require.NoError(t, err)
	h.deliver(t)
	assert.False(t, h.content(t, "noor", once.ID), "a held chat wakes nobody")
	assert.Empty(t, h.inbox(t, "noor"))
	require.Len(t, h.held(t), 2)

	require.NoError(t, h.Approve(t.Context(), once.ID, false))
	require.NoError(t, h.Refuse(t.Context(), refused.ID))
	h.deliver(t)

	assert.True(t, h.content(t, "noor", once.ID))
	assert.Empty(t, h.inbox(t, "noor"))
	assert.Empty(t, h.held(t))
	assert.ErrorIs(t, h.Approve(t.Context(), once.ID, false), message.ErrUnknown)
	assert.ErrorIs(t, h.Refuse(t.Context(), refused.ID), message.ErrUnknown)

	again, err := h.post(t, message.KindChat, "mira", "noor", "again", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateHeld, again.State, "approved once only")
	require.NoError(t, h.Approve(t.Context(), again.ID, true))
	after, err := h.post(t, message.KindChat, "mira", "noor", "now freely", "")
	require.NoError(t, err)
	assert.Equal(t, message.StateSent, after.State)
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

	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 0, Wakes: 32})
	_, err = h.post(t, message.KindChat, "mira", "noor", "too deep", "")
	assert.ErrorIs(t, err, message.ErrDenied)
}

func TestApprove_WakesNobodyPastTheChainsLimit(t *testing.T) {
	h := team(t)
	_, err := h.post(t, message.KindChat, participant.OwnerID, "mira", "start", "")
	require.NoError(t, err)
	held, err := h.post(t, message.KindChat, "mira", "noor", "wake", "")
	require.NoError(t, err)
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 30, WakeDepth: 8, Wakes: 1})

	assert.ErrorIs(t, h.Approve(t.Context(), held.ID, true), message.ErrDenied)
	assert.Len(t, h.held(t), 1)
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

func TestDeliver_KeepsABotsResultForABotAsMail(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	asked, err := h.post(t, message.KindChat, "mira", "noor", "do it", "")
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("noor", asked.ID, v1alpha1.OutcomeDone, "did it"))

	replies := h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, message.KindMail, replies[0].Kind)
	require.Len(t, h.inbox(t, "mira"), 1)
	assert.Equal(t, "did it", h.inbox(t, "mira")[0].Body)
	assert.Equal(t, asked.Chain, replies[0].Chain)
	assert.Equal(t, asked.Depth+1, replies[0].Depth)
	h.deliver(t)
	assert.False(t, h.content(t, "mira", replies[0].ID), "a result wakes no bot")
	answer, err := h.post(t, message.KindChat, "noor", "mira", "done", asked.ID)
	require.NoError(t, err)
	assert.Equal(t, message.StateSent, answer.State, "the result is not the one reply")
}

func TestUseTool_AsksTheOwnerOnce(t *testing.T) {
	h := team(t)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "web.fetch"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "web.fetch"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "shell"), message.ErrNeedsGrant)
	requests, err := h.Requests(t.Context())
	require.NoError(t, err)
	require.Len(t, requests, 2)

	require.NoError(t, h.Grant(t.Context(), requests[0].ID))
	require.NoError(t, h.Decline(t.Context(), requests[1].ID))

	assert.NoError(t, h.UseTool(t.Context(), "mira", "web.fetch"))
	assert.ErrorIs(t, h.UseTool(t.Context(), "mira", "shell"), message.ErrNeedsGrant)
	assert.ErrorIs(t, h.Grant(t.Context(), requests[1].ID), message.ErrUnknown)
}
