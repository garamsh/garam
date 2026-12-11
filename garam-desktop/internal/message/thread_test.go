package message_test

import (
	"strings"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// askIn is the owner's chat to bot in thread.
func (h *hub) askIn(t *testing.T, bot, thread, body string) (message.Message, error) {
	t.Helper()
	return h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: bot, Body: body, Thread: thread,
	})
}

// input is what the daemon was given for the task id.
func (h *hub) input(t *testing.T, id string) string {
	t.Helper()
	v, ok := h.inputs.Load(id)
	require.True(t, ok, "the task %s was given", id)
	return v.(string)
}

// turn is the owner's chat in thread, given to the bot and answered.
func (h *hub) turn(t *testing.T, thread, body, answer string) message.Message {
	t.Helper()
	m, err := h.askIn(t, "mira", thread, body)
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, answer))
	h.deliver(t)
	return m
}

func (h *hub) thread(t *testing.T, title string) message.Thread {
	t.Helper()
	th, err := h.CreateThread(t.Context(), "mira", title)
	require.NoError(t, err)
	return th
}

func (h *hub) saidIn(t *testing.T, thread string) []string {
	t.Helper()
	all, err := h.ConversationIn(t.Context(), participant.OwnerID, "mira", thread)
	require.NoError(t, err)
	said := make([]string, 0, len(all))
	for _, e := range all {
		said = append(said, e.Sender+": "+e.Body)
	}
	return said
}

func TestThreads_AlternatingConversationsNeverMixTheirContext(t *testing.T) {
	h := newHub(t)
	alpha, beta := h.thread(t, "Trip to Busan"), h.thread(t, "Tax forms")

	h.turn(t, "", "default one", "default answer one")
	h.turn(t, alpha.ID, "alpha one", "alpha answer one")
	h.turn(t, beta.ID, "beta one", "beta answer one")
	a2 := h.turn(t, alpha.ID, "alpha two", "alpha answer two")
	b2 := h.turn(t, beta.ID, "beta two", "beta answer two")
	d2 := h.turn(t, "", "default two", "default answer two")

	assert.Equal(t, []string{
		"owner: default one", "mira: default answer one", "owner: default two", "mira: default answer two",
	}, h.saidIn(t, message.DefaultThread))
	assert.Equal(t, []string{
		"owner: alpha one", "mira: alpha answer one", "owner: alpha two", "mira: alpha answer two",
	}, h.saidIn(t, alpha.ID))
	assert.Equal(t, []string{
		"owner: beta one", "mira: beta answer one", "owner: beta two", "mira: beta answer two",
	}, h.saidIn(t, beta.ID))

	inA, inB, inD := h.input(t, a2.ID), h.input(t, b2.ID), h.input(t, d2.ID)
	assert.Contains(t, inA, "Trip to Busan")
	assert.Contains(t, inA, "owner: alpha one")
	assert.Contains(t, inA, "you: alpha answer one")
	assert.Contains(t, inA, "/workspace/handoff/owner--"+alpha.ID+".md")
	for _, foreign := range []string{"beta", "default", "Tax forms", beta.ID} {
		assert.NotContains(t, inA, foreign, "alpha's input holds nothing of another conversation")
	}
	assert.Contains(t, inB, "owner: beta one")
	for _, foreign := range []string{"alpha", "default", "Trip to Busan", alpha.ID} {
		assert.NotContains(t, inB, foreign, "beta's input holds nothing of another conversation")
	}
	assert.Equal(t, "From: owner (the owner)\n\ndefault two", inD,
		"the default conversation is told as before, with no other conversation's words")
}

func TestThreads_AnswerOfATopicTaskStaysInItsConversation(t *testing.T) {
	h := newHub(t)
	topic := h.thread(t, "Topic")
	h.turn(t, topic.ID, "hello", "hi")

	all, err := h.Conversations(t.Context(), participant.OwnerID)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, topic.ID, all[0].Thread)
	assert.Equal(t, "mira", all[0].With)
	assert.Equal(t, "hi", all[0].Last.Body)
	assert.Empty(t, h.saidIn(t, message.DefaultThread))
}

func TestThreads_AreCreatedListedRenamedAndClosed(t *testing.T) {
	h := newHub(t)
	first, second := h.thread(t, "  First  "), h.thread(t, "Second")
	assert.Equal(t, "First", first.Title)

	all, err := h.Threads(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, all, 3)
	assert.Equal(t, message.DefaultThread, all[0].ID)
	assert.Equal(t, []string{first.ID, second.ID}, []string{all[1].ID, all[2].ID})

	require.NoError(t, h.RenameThread(t.Context(), first.ID, "Renamed"))
	h.turn(t, first.ID, "keep this", "kept")
	require.NoError(t, h.CloseThread(t.Context(), first.ID))

	all, err = h.Threads(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, all, 2, "a closed conversation is no longer listed")
	assert.Equal(t, second.ID, all[1].ID)
	assert.Equal(t, []string{"owner: keep this", "mira: kept"}, h.saidIn(t, first.ID), "but it stays readable")
	_, err = h.askIn(t, "mira", first.ID, "more")
	assert.ErrorIs(t, err, message.ErrThreadClosed)
}

func TestThreads_RefuseWhatTheyCannotBe(t *testing.T) {
	h := team(t)
	topic := h.thread(t, "Mira's")

	_, err := h.CreateThread(t.Context(), "mira", "  ")
	assert.ErrorIs(t, err, message.ErrThreadTitle)
	_, err = h.CreateThread(t.Context(), "mira", strings.Repeat("x", message.ThreadTitleMax+1))
	assert.ErrorIs(t, err, message.ErrThreadTitle)
	_, err = h.CreateThread(t.Context(), participant.OwnerID, "the owner is no bot")
	assert.ErrorIs(t, err, message.ErrThread)
	_, err = h.CreateThread(t.Context(), "nobody", "no one")
	assert.Error(t, err)

	assert.ErrorIs(t, h.RenameThread(t.Context(), message.DefaultThread, "x"), message.ErrDefaultThread)
	assert.ErrorIs(t, h.CloseThread(t.Context(), message.DefaultThread), message.ErrDefaultThread)
	assert.ErrorIs(t, h.RenameThread(t.Context(), "gone", "x"), message.ErrThread)
	assert.ErrorIs(t, h.CloseThread(t.Context(), "gone"), message.ErrThread)
	assert.ErrorIs(t, h.RenameThread(t.Context(), topic.ID, ""), message.ErrThreadTitle)

	_, err = h.askIn(t, "noor", topic.ID, "mira's conversation, noor's chat")
	assert.ErrorIs(t, err, message.ErrThread, "a conversation is its bot's alone")
	_, err = h.askIn(t, "mira", "gone", "no such")
	assert.ErrorIs(t, err, message.ErrThread)
	_, err = h.Send(t.Context(), message.Draft{
		Kind: message.KindMail, Sender: participant.OwnerID, Recipient: "mira", Body: "mail", Thread: topic.ID,
	})
	assert.ErrorIs(t, err, message.ErrThread, "mail is in no conversation")
	_, err = h.ConversationIn(t.Context(), participant.OwnerID, "noor", topic.ID)
	assert.ErrorIs(t, err, message.ErrThread)
}

func TestThreads_ABotsChatNamesTheConversationItAnswers(t *testing.T) {
	h := newHub(t)
	h.grant(t, "mira", permission.ActionChatSend, participant.OwnerID)
	alpha, beta := h.thread(t, "Alpha"), h.thread(t, "Beta")
	task, err := h.askIn(t, "mira", alpha.ID, "ask me later")
	require.NoError(t, err)
	chat := func(thread string) (message.Message, error) {
		return h.Send(t.Context(), message.Draft{
			Kind: message.KindChat, Sender: "mira", Recipient: participant.OwnerID,
			Body: "to " + thread, Thread: thread, Task: task.ID,
		})
	}

	own, err := chat("")
	require.NoError(t, err)
	assert.Equal(t, alpha.ID, own.Thread, "unnamed, it answers its task's conversation")
	named, err := chat(beta.ID)
	require.NoError(t, err)
	assert.Equal(t, beta.ID, named.Thread)
	def, err := chat(message.DefaultThread)
	require.NoError(t, err)
	assert.Equal(t, message.DefaultThread, def.Thread)

	assert.Equal(t, []string{"owner: ask me later", "mira: to "}, h.saidIn(t, alpha.ID))
	assert.Equal(t, []string{"mira: to " + beta.ID}, h.saidIn(t, beta.ID))
	assert.Equal(t, []string{"mira: to default"}, h.saidIn(t, message.DefaultThread))

	_, err = chat("gone")
	assert.ErrorIs(t, err, message.ErrThread)
	require.NoError(t, h.CloseThread(t.Context(), beta.ID))
	_, err = chat(beta.ID)
	assert.ErrorIs(t, err, message.ErrThreadClosed)
}

func TestThreads_ABotCannotNameAnotherBotsConversation(t *testing.T) {
	h := team(t)
	h.grant(t, "noor", permission.ActionChatSend, participant.OwnerID)
	mine := h.thread(t, "Mira's")
	task, err := h.ask(t, "noor", "hello")
	require.NoError(t, err)

	_, err = h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "noor", Recipient: participant.OwnerID,
		Body: "intruding", Thread: mine.ID, Task: task.ID,
	})

	assert.ErrorIs(t, err, message.ErrThread)
	assert.Empty(t, h.saidIn(t, mine.ID))
}

func TestThreads_TheirHistoryIsBoundedAndFitsTheDaemon(t *testing.T) {
	h := newHub(t)
	topic := h.thread(t, "Long")
	for i := range 25 {
		h.turn(t, topic.ID, strings.Repeat("q", 600)+string(rune('A'+i)), "a")
	}
	last := h.turn(t, topic.ID, "latest", "a")

	in := h.input(t, last.ID)
	assert.Equal(t, 20, strings.Count(in, "\n- "), "the last twenty messages")
	assert.NotContains(t, in, strings.Repeat("q", 501), "each is clipped")
	assert.True(t, h.Fits(in))

	_, err := h.askIn(t, "mira", topic.ID, strings.Repeat("z", 1<<20))
	assert.ErrorIs(t, err, message.ErrBody)
}
