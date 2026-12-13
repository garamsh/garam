package message_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

func (h *hub) events(t *testing.T, bot string) []message.Event {
	t.Helper()
	all, err := h.Events(t.Context(), participant.OwnerID, bot)
	require.NoError(t, err)
	return all
}

func TestEvents_ShowToolUsesOfTheTasksOfTheConversation(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	require.NoError(t, h.RecordToolUse(t.Context(), "mira", start.ID, "send_chat"))
	require.NoError(t, h.RecordToolUse(t.Context(), "mira", start.ID, "read_mail"))

	got := h.events(t, "mira")

	require.Len(t, got, 2)
	assert.Equal(t, message.EventToolUse, got[0].Kind)
	assert.Equal(t, "mira", got[0].Sender)
	assert.Equal(t, start.ID, got[0].Task)
	assert.Equal(t, "send_chat", got[0].Tool)
	assert.Equal(t, "read_mail", got[1].Tool)
	assert.Empty(t, h.events(t, "noor"), "another bot's conversation has none of them")
}

func TestEvents_ShowAnotherBotsAnswerIntoTheChain(t *testing.T) {
	h := team(t)
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	h.grant(t, "noor", permission.ActionChatSend, "mira")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.act(t, start, message.KindChat, "noor", "do it", "")
	require.NoError(t, err)
	h.deliver(t)
	_, err = h.act(t, asked, message.KindChat, "mira", "done it", "")
	require.NoError(t, err)

	var got []message.Event
	for _, e := range h.events(t, "mira") {
		if e.Kind == message.EventAnswer {
			got = append(got, e)
		}
	}

	require.Len(t, got, 1)
	assert.Equal(t, "noor", got[0].Sender)
	assert.Equal(t, "done it", got[0].Body)
	assert.Equal(t, start.ID, got[0].Task)
}

func TestRecordToolUse_KeepsTheNewestOfAConversation(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	other, err := h.ask(t, "noor", "start")
	require.NoError(t, err)
	require.NoError(t, h.RecordToolUse(t.Context(), "noor", other.ID, "kept_elsewhere"))
	for i := range message.MaxToolUses + 5 {
		require.NoError(t, h.RecordToolUse(t.Context(), "mira", start.ID, fmt.Sprintf("tool_%03d", i)))
	}

	got := h.events(t, "mira")

	require.Len(t, got, message.MaxToolUses)
	assert.Equal(t, "tool_005", got[0].Tool, "the oldest five were dropped")
	assert.Equal(t, fmt.Sprintf("tool_%03d", message.MaxToolUses+4), got[len(got)-1].Tool)
	assert.Len(t, h.events(t, "noor"), 1, "another conversation keeps its own")
}

func TestEvents_AnswerTheNewestOnly(t *testing.T) {
	h := team(t)
	h.limits(t, permission.Settings{BotToBot: true, MailsPerHour: 1000, WakeDepth: 8, Wakes: 1000})
	h.grant(t, "mira", permission.ActionChatSend, "noor")
	h.grant(t, "noor", permission.ActionChatSend, "mira")
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	asked, err := h.act(t, start, message.KindChat, "noor", "do it", "")
	require.NoError(t, err)
	h.deliver(t)
	for i := range message.MaxEvents + 3 {
		_, err = h.act(t, asked, message.KindChat, "mira", fmt.Sprintf("answer %03d", i), "")
		require.NoError(t, err)
	}

	got := h.events(t, "mira")

	require.Len(t, got, message.MaxEvents)
	assert.Equal(t, "answer 003", got[0].Body)
	assert.Equal(t, fmt.Sprintf("answer %03d", message.MaxEvents+2), got[len(got)-1].Body)
}

func TestEvents_ShowTheWorkerStartingTheTask(t *testing.T) {
	h := team(t)
	start, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	assert.Empty(t, h.events(t, "mira"), "a task nobody has taken up has no start")

	h.deliver(t)
	assert.Empty(t, h.events(t, "mira"), "a task the daemon holds waiting has not started")

	require.NoError(t, h.api.StartMessageTask("mira", "start", start.ID))
	h.deliver(t)
	got := h.events(t, "mira")

	require.Len(t, got, 1)
	assert.Equal(t, message.EventWorkerStart, got[0].Kind)
	assert.Equal(t, "mira", got[0].Sender)
	assert.Equal(t, start.ID, got[0].Task)
	assert.False(t, got[0].At.IsZero())
	h.deliver(t)
	assert.Equal(t, got, h.events(t, "mira"), "a later read keeps the first start")
	assert.Empty(t, h.events(t, "noor"), "another bot's conversation has none of them")
}

func TestEvents_ShowTheStartOfATaskTheDaemonAlreadyHeldWhenItBegins(t *testing.T) {
	h := team(t)
	h.lost = 1
	task, err := h.ask(t, "mira", "start")
	require.NoError(t, err)

	h.deliver(t)
	h.deliver(t)
	assert.Empty(t, h.events(t, "mira"), "a task held and not begun has no start")

	require.NoError(t, h.api.StartMessageTask("mira", "start", task.ID))
	h.deliver(t)

	got := h.events(t, "mira")
	require.Len(t, got, 1)
	assert.Equal(t, task.ID, got[0].Task)
}

func TestEvents_ShowTheStartOfATaskThatBeganAndEndedBetweenTwoReads(t *testing.T) {
	h := team(t)
	task, err := h.ask(t, "mira", "start")
	require.NoError(t, err)
	h.deliver(t)
	require.NoError(t, h.api.StartMessageTask("mira", "start", task.ID))
	require.NoError(t, h.api.FinishMessage("mira", task.ID, v1alpha1.OutcomeDone, "done"))

	h.deliver(t)

	got := h.events(t, "mira")
	require.Len(t, got, 1, "the start of a task already ended")
	assert.Equal(t, message.EventWorkerStart, got[0].Kind)
}

func TestEvents_AnswerTheNewestWhenThereAreMoreThanTheCap(t *testing.T) {
	h := team(t)
	first, err := h.ask(t, "mira", "first")
	require.NoError(t, err)
	for range message.MaxToolUses {
		require.NoError(t, h.RecordToolUse(t.Context(), "mira", first.ID, "read_mail"))
	}
	h.deliver(t)
	last := first
	for i := range message.MaxEvents - message.MaxToolUses + 5 {
		next, err := h.ask(t, "mira", fmt.Sprintf("task %d", i))
		require.NoError(t, err)
		require.NoError(t, h.api.FinishMessage("mira", last.ID, v1alpha1.OutcomeDone, ""))
		h.deliver(t)
		h.deliver(t)
		require.NoError(t, h.api.StartMessageTask("mira", "task", next.ID))
		h.deliver(t)
		last = next
	}

	got := h.events(t, "mira")

	require.Len(t, got, message.MaxEvents)
	assert.Equal(t, message.EventToolUse, got[0].Kind, "the oldest events are the ones dropped")
	assert.Equal(t, message.EventWorkerStart, got[len(got)-1].Kind)
	assert.Equal(t, last.ID, got[len(got)-1].Task, "the newest start is kept")
}

func TestWaiting_ListsTheTasksThatWaitForTheBotOldestFirst(t *testing.T) {
	h := team(t)
	first, err := h.ask(t, "mira", "first")
	require.NoError(t, err)
	second, err := h.ask(t, "mira", "second")
	require.NoError(t, err)
	_, err = h.ask(t, "noor", "elsewhere")
	require.NoError(t, err)

	waiting, err := h.Waiting(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, waiting, 2)
	assert.Equal(t, []string{first.ID, second.ID}, []string{waiting[0].ID, waiting[1].ID})

	h.deliver(t)
	waiting, err = h.Waiting(t.Context(), "mira")
	require.NoError(t, err)
	require.Len(t, waiting, 1, "the one the bot took up no longer waits")
	assert.Equal(t, second.ID, waiting[0].ID)
	assert.Equal(t, message.TaskPending, waiting[0].Task)
}
