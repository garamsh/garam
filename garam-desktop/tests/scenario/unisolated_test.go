package scenario_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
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
		keepingTasks(cowork)(p)
		p.Comments = cowork
		p.Seats = developing{SeatPlace: p.Daemon, on: &on}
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
	id := taskOf(t, text(t, given))
	// What mira gave in the owner's chat the owner asked for, so mira is
	// not in it and the comment is written to the record.
	_, err = cowork.TaskRecords().Comment(t.Context(), id, "mira", uuid.NewString(), "[@noor](person:noor) see this")
	require.NoError(t, err)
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
		assert.NotContains(t, got, "see this", one.name)
		assert.Contains(t, got, "Something waits for your owner", one.name)
	}
	for _, one := range []struct {
		name      string
		arguments any
	}{
		{tasktool.ReadTask, map[string]any{"id": id}},
		{tasktool.TakeTask, map[string]any{"id": id, "over": ""}},
		{tasktool.AnswerTask, map[string]any{"id": id, "over": "", "question": "q", "words": "yes"}},
		{tasktool.CommentOnTask, map[string]any{"id": id, "body": "noted"}},
	} {
		got, failed := says(one.name, one.arguments)
		assert.True(t, failed, one.name)
		assert.NotContains(t, got, "Ship it", one.name)
		assert.Contains(t, got, "waits for your owner", one.name)
	}

	// A task is no page, so the page tools reach none of it.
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
		assert.NotContains(t, got, "see this", one.name)
	}

	// Isolated again, it is read them.
	on = false
	got, failed := says(tasktool.ReadTask, map[string]any{"id": id})
	require.False(t, failed, got)
	assert.Contains(t, got, "Ship it")
	assert.Contains(t, got, "see this")
}
