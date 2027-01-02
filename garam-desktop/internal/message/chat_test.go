package message_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

func (h *hub) chat(t *testing.T) message.Conversation {
	t.Helper()
	all, err := h.Conversations(t.Context(), participant.OwnerID)
	require.NoError(t, err)
	require.Len(t, all, 1)
	return all[0]
}

func TestDeleteChat_RemovesTheWordsTheirFilesAndTheDaemonsMessages(t *testing.T) {
	h := newHub(t)
	first, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: participant.OwnerID, Recipient: "mira", Body: "one", Own: true,
		Files: []message.Upload{{Name: "a.txt", Data: []byte("a")}},
	})
	require.NoError(t, err)
	h.deliver(t)
	second := h.send(t, "two")
	name := "Plans"
	require.NoError(t, h.SetChat(t.Context(), "mira", message.ChatChange{Name: &name}))

	deleted, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	assert.Empty(t, deleted.KeptBy)
	assert.Empty(t, h.said(t))
	assert.False(t, h.waiting(t, first.ID))
	h.deliver(t)
	assert.False(t, h.waiting(t, second.ID), "a task that was waiting is given to nobody")
	_, err = h.kept.File(t.Context(), first.ID, 0)
	assert.ErrorIs(t, err, message.ErrNoFile)
	h.send(t, "anew")
	assert.Empty(t, h.chat(t).Name)
}

func TestDeleteChat_AForgetThatFailsKeepsTheWordsAndGivesNoMoreTasks(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.send(t, "two")
	h.deliver(t)
	h.unforgetting = message.ErrUnreachable

	_, err := h.DeleteChat(t.Context(), "mira")

	require.ErrorIs(t, err, message.ErrUnreachable)
	assert.Equal(t, [][3]string{{"owner", "one", "given"}, {"owner", "two", "failed"}}, h.said(t))

	h.unforgetting, h.keptBy, h.missing = nil, "opencode", "sqlite3"
	deleted, err := h.DeleteChat(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "opencode", deleted.KeptBy)
	assert.Equal(t, "sqlite3", deleted.Missing)
	assert.Empty(t, h.said(t))
}

func TestDeleteChat_HoldsNoDeliveryToABotOutsideTheChat(t *testing.T) {
	h := team(t)
	h.send(t, "one")
	var other message.Message
	h.forgetting = func() {
		h.forgetting = nil
		var err error
		other, err = h.ask(t, "noor", "meanwhile")
		require.NoError(t, err)
		h.deliver(t)
	}

	_, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	_, given := h.inputs.Load(other.ID)
	assert.True(t, given)
}

func TestDeleteChat_KeepsWhatIsSaidMeanwhileAndGivesTheBotNothingOfItMeanwhile(t *testing.T) {
	h := newHub(t)
	first := h.send(t, "one")
	h.deliver(t)
	var late message.Message
	h.forgetting = func() {
		h.forgetting = nil
		late = h.send(t, "meanwhile")
		_, err := h.Send(t.Context(), message.Draft{
			Kind: message.KindChat, Sender: "mira", Recipient: participant.OwnerID, Body: "a late answer", Task: first.ID,
		})
		require.NoError(t, err)
		h.deliver(t)
	}

	_, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	_, given := h.inputs.Load(late.ID)
	assert.False(t, given, "a bot whose chat is being deleted is given nothing")
	assert.Equal(t, []string{"meanwhile"}, h.bodies(t), "what answers a deleted message goes with it")
	_, err = h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "mira", Recipient: participant.OwnerID, Body: "a later answer", Task: first.ID,
	})
	require.ErrorIs(t, err, message.ErrNoTask)
	h.deliver(t)
	_, given = h.inputs.Load(late.ID)
	assert.True(t, given, "and is given once the deletion is over")
}

func TestDeleteChat_SaysWhereABotOfItIsGoneFromTheDaemon(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	h.deliver(t)
	h.unforgetting = message.ErrGone

	deleted, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	assert.True(t, deleted.BotRemoved)
	assert.Empty(t, h.said(t))
}

func TestSetChat_NamesAndArchivesAChatWhichAMessageTakesOutOfTheArchive(t *testing.T) {
	h := newHub(t)
	h.send(t, "one")
	name, archived := "  Plans ", true

	require.NoError(t, h.SetChat(t.Context(), "mira", message.ChatChange{Name: &name, Archived: &archived}))

	assert.Equal(t, "Plans", h.chat(t).Name)
	assert.True(t, h.chat(t).Archived)
	h.send(t, "two")
	assert.False(t, h.chat(t).Archived)
	assert.Equal(t, "Plans", h.chat(t).Name)
	long := strings.Repeat("a", message.MaxChatName+1)
	assert.ErrorIs(t, h.SetChat(t.Context(), "mira", message.ChatChange{Name: &long}), message.ErrChatName)
}

func TestSend_RefusesAChatTheMessageCannotBeIn(t *testing.T) {
	h := newHub(t)
	for name, d := range map[string]message.Draft{
		"a chat the bot has none of": {Kind: message.KindChat, Sender: "owner", Recipient: "mira", Chat: "juno"},
		"a chat for mail":            {Kind: message.KindMail, Sender: "owner", Recipient: "mira", Chat: "mira"},
	} {
		d.Body = name
		_, err := h.Send(t.Context(), d)
		assert.ErrorIs(t, err, message.ErrUnknownChat, name)
	}

	m, err := h.Send(t.Context(), message.Draft{Kind: message.KindChat, Sender: "owner", Recipient: "mira", Chat: "mira", Body: "in the first"})

	require.NoError(t, err)
	assert.Equal(t, "mira", m.Chat)
}

// makeChats restarts h as a hub that begins further chats.
func (h *hub) makeChats(t *testing.T) {
	t.Helper()
	h.close()
	h.newChats = true
	h.start(t)
}

// beginChat begins another chat with mira by body.
func (h *hub) beginChat(t *testing.T, body string) message.Message {
	t.Helper()
	m, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "owner", Recipient: "mira", Body: body, NewChat: true,
	})
	require.NoError(t, err)
	return m
}

func (h *hub) named(t *testing.T, id string) [2]string {
	t.Helper()
	chat, err := h.Chat(t.Context(), id)
	require.NoError(t, err)
	return [2]string{chat.Name, string(chat.NamedBy)}
}

func TestSend_BeginsNoFurtherChatUnlessTheHubMakesThem(t *testing.T) {
	h := newHub(t)
	h.send(t, "the first")

	_, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "owner", Recipient: "mira", Body: "another", NewChat: true,
	})

	require.ErrorIs(t, err, message.ErrNoNewChats)
	chats, err := h.Chats(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, chats, 1)
	assert.Equal(t, "mira", chats[0].ID)
}

func TestSend_BeginsAChatByItsFirstMessage(t *testing.T) {
	h := newHub(t)
	h.makeChats(t)
	h.send(t, "the first")

	m := h.beginChat(t, "  Sum the quarterly figures for the board, please\nAll of them.")

	assert.NotEqual(t, "mira", m.Chat)
	assert.Equal(t, [2]string{"Sum the quarterly figures for the board,…", "message"}, h.named(t, m.Chat))
	chats, err := h.Chats(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, chats, 2)
	assert.Equal(t, m.Chat, chats[1].ID)
}

func TestNameWork_NamesAFurtherChatOnceAndNeverOverTheOwner(t *testing.T) {
	h := newHub(t)
	h.makeChats(t)
	m := h.beginChat(t, "Sum them")
	h.deliver(t)

	require.NoError(t, h.NameWork(t.Context(), "mira", m.ID, "Sums", nil, nil))
	require.NoError(t, h.NameWork(t.Context(), "mira", m.ID, "Totals", nil, nil))
	assert.Equal(t, [2]string{"Sums", "bot"}, h.named(t, m.Chat))

	name := "Mine"
	require.NoError(t, h.SetChat(t.Context(), m.Chat, message.ChatChange{Name: &name}))
	require.NoError(t, h.NameWork(t.Context(), "mira", m.ID, "Totals", nil, nil))
	assert.Equal(t, [2]string{"Mine", "owner"}, h.named(t, m.Chat))
}

func TestNameWork_LeavesTheFirstChatUnnamed(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "Sum them")
	h.deliver(t)

	require.NoError(t, h.NameWork(t.Context(), "mira", m.ID, "Sums", nil, nil))

	assert.Equal(t, [2]string{"", ""}, h.named(t, "mira"))
}

func TestStartGiven_PutsTheAnswerOfACallIntoTheChatThatAskedForIt(t *testing.T) {
	h := newHub(t)
	h.makeChats(t)
	m := h.beginChat(t, "Post it")
	h.deliver(t)
	h.answer(t, m, "Waiting for a person.")

	h.startGiven(t, "answered", message.GivenWork{Calls: []string{"call-1"}, Owners: true, AskedIn: m.ID})

	answered, err := h.kept.Message(t.Context(), "answered")
	require.NoError(t, err)
	assert.Equal(t, m.Chat, answered.Chat)
}

func TestFollowing_GoesOnInTheChatThatAsked(t *testing.T) {
	h := newHub(t)
	h.makeChats(t)
	asked := h.beginChat(t, "Which day?")

	next, err := h.Following(asked, "Monday", "card", "note", true)
	require.NoError(t, err)
	require.NoError(t, h.kept.Add(t.Context(), next, "mira"))

	kept, err := h.kept.Message(t.Context(), next.ID)
	require.NoError(t, err)
	assert.Equal(t, asked.Chat, kept.Chat)
}

// A chat's task is of its own lane from the first message on.
func TestSend_GivesAFurtherChatsTasksOneLane(t *testing.T) {
	h := newHub(t)
	h.makeChats(t)
	first := h.beginChat(t, "one")
	second, err := h.Send(t.Context(), message.Draft{
		Kind: message.KindChat, Sender: "owner", Recipient: "mira", Chat: first.Chat, Body: "two",
	})
	require.NoError(t, err)

	chat, err := h.Chat(t.Context(), first.Chat)
	require.NoError(t, err)
	waiting, err := h.kept.Waiting(t.Context(), "mira")
	require.NoError(t, err)
	lanes := map[string]string{}
	for _, task := range waiting {
		lanes[task.Message.ID] = task.Lane
	}

	assert.NotEqual(t, "mira", chat.Lane())
	assert.Equal(t, map[string]string{first.ID: chat.Lane(), second.ID: chat.Lane()}, lanes)
}

func TestConversations_TitleAChatByTheOwnersNameElseItsWorkElseItsFirstWords(t *testing.T) {
	h := newHub(t)
	h.makeChats(t)
	first := h.send(t, "Sum the quarterly figures for the board, please\nAll of them.")
	further := h.beginChat(t, "Plan a trip")
	titles := func() map[string][2]string {
		all, err := h.Conversations(t.Context(), "owner")
		require.NoError(t, err)
		got := map[string][2]string{}
		for _, c := range all {
			got[c.Chat] = [2]string{c.Name, c.Title}
		}
		return got
	}

	assert.Equal(t, map[string][2]string{
		"mira":       {"", "Sum the quarterly figures for the board,…"},
		further.Chat: {"", "Plan a trip"},
	}, titles())

	h.deliver(t)
	require.NoError(t, h.NameWork(t.Context(), "mira", first.ID, "Sums", nil, nil))
	name := "Mine"
	require.NoError(t, h.SetChat(t.Context(), further.Chat, message.ChatChange{Name: &name}))

	assert.Equal(t, map[string][2]string{
		"mira":       {"", "Sums"},
		further.Chat: {"Mine", "Mine"},
	}, titles())
}
