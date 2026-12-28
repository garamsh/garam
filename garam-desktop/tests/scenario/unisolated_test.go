package scenario_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// TestUnisolated_ABotIsNotReadOutWhatMayNotWakeIt holds ADR-0451 decision 12
// in the hub as the app wires it: another bot's mail and task wait for the
// owner, and the owner's are given.
func TestUnisolated_ABotIsNotReadOutWhatMayNotWakeIt(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	on := false
	s := beginWith(t, func(p *app.HubParts) {
		p.Cowork, p.Tasks, p.HeldTasks, p.Comments = cowork, cowork, cowork, cowork
		p.Seats = developing{SeatPlace: p.Daemon, on: &on}
		p.Comments = cowork
	})
	s.hub.BotComments.Through(app.NewCoworkCommentService(
		app.NewCoworkShareService(cowork, nil, cowork.Shares(), cowork, noMarks{}, func(string, any) {})))
	for _, name := range []string{"mira", "noor"} {
		_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: name, SOUL: "You help."})
		require.NoError(t, err)
	}
	require.NoError(t, s.hub.Messages.SetWakesFromBots(t.Context(), "noor", false))
	s.serve(t)
	s.chat(t, "mira", "write to noor")
	first := s.wake(t, "mira")
	sent := s.call(t, "mira", bottool.SendMail, map[string]any{"to": "noor", "text": "the plan"})
	require.False(t, sent.IsError, text(t, sent))
	given := s.call(t, "mira", tasktool.GiveTask, map[string]string{"to": "noor", "title": "Ship it"})
	require.False(t, given.IsError, text(t, given))
	var task struct {
		Task struct{ ID string }
		ID   string
	}
	require.NoError(t, json.Unmarshal([]byte(text(t, given)), &task))
	id := task.ID + task.Task.ID
	require.NotEmpty(t, id, text(t, given))
	said := s.call(t, "mira", hubtool.CommentOnPage, map[string]string{"page": id, "text": "[@noor](person:noor) see this"})
	require.False(t, said.IsError, "%s", text(t, said))
	s.end(t, "mira", first.id, "sent")

	on = true
	s.chat(t, "noor", "read your mail")
	s.wake(t, "noor")
	says := func(name string, arguments any) (string, bool) {
		a := s.call(t, "noor", name, arguments)
		return text(t, a), a.IsError
	}
	for _, one := range []struct {
		name      string
		arguments any
	}{
		{bottool.ListInbox, map[string]any{}},
		{tasktool.ListTasks, map[string]any{}},
	} {
		got, failed := says(one.name, one.arguments)
		require.False(t, failed, got)
		assert.NotContains(t, got, "the plan", one.name)
		assert.NotContains(t, got, "Ship it", one.name)
		assert.Contains(t, got, "Something waits for your owner", one.name)
	}
	for _, one := range []struct {
		name      string
		arguments any
	}{
		{tasktool.ReadTask, map[string]any{"id": id}},
		{tasktool.TakeTask, map[string]any{"id": id, "over": ""}},
		{tasktool.AnswerTask, map[string]any{"id": id, "over": "", "question": "q", "words": "yes"}},
	} {
		got, failed := says(one.name, one.arguments)
		assert.True(t, failed, one.name)
		assert.NotContains(t, got, "Ship it", one.name)
		assert.Contains(t, got, "waits for your owner", one.name)
	}

	for _, one := range []struct {
		name      string
		arguments any
	}{
		{bottool.FindInCowork, map[string]any{"query": "Ship"}},
		{bottool.ReadNode, map[string]any{"id": id}},
		{hubtool.ListComments, map[string]any{"page": id}},
		{hubtool.CommentOnPage, map[string]any{"page": id, "text": "noted"}},
	} {
		got, _ := says(one.name, one.arguments)
		assert.NotContains(t, got, "Ship it", one.name)
		assert.Contains(t, got, "waits for your owner", one.name)
	}

	// The notice of the comment is held by the task it is on.
	inbox, _ := says(bottool.ListInbox, map[string]any{})
	assert.Contains(t, inbox, "mention", inbox)

	// Isolated again, it is read them.
	on = false
	got, failed := says(tasktool.ReadTask, map[string]any{"id": id})
	require.False(t, failed, got)
	assert.Contains(t, got, "Ship it")
}
