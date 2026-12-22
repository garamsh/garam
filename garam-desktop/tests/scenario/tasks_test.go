package scenario_test

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
)

// taskOf is the ID of the task a task tool answered.
func taskOf(t *testing.T, answer string) string {
	t.Helper()
	var out struct {
		Task struct{ ID string } `json:"task"`
	}
	require.NoError(t, json.Unmarshal([]byte(answer), &out), answer)
	return out.Task.ID
}

// TestTasks_ASubscriptionBotWorksThemInItsOwnersChatAndAFiringIsHeld
// holds over the whole hub that a bot on a subscription is served the
// task tools in the task its owner's chat started, where what it gives
// another is its owner's asking; that the same call from an
// automation's firing waits for the owner's grant; and that neither
// starts the bot that is given one.
func TestTasks_ASubscriptionBotWorksThemInItsOwnersChatAndAFiringIsHeld(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := beginWith(t, func(p *app.HubParts) { p.Cowork, p.Tasks = cowork, cowork })
	ctx := t.Context()
	// The place keeps a login for claude-code, so mira runs on a
	// subscription.
	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	noor, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "noor", SOUL: "You help."})
	require.NoError(t, err)
	_, err = s.hub.Participants.SetEngine(ctx, noor.ID, "codex")
	require.NoError(t, err)
	s.serve(t)

	s.chat(t, mira.ID, "Have noor ship it.")
	task := s.wake(t, mira.ID)
	given := s.call(t, mira.ID, tasktool.GiveTask, map[string]string{"to": noor.ID, "title": "Ship"})
	require.False(t, given.IsError, text(t, given))
	kept, err := s.hub.Tasks.Task(ctx, noor.ID, taskOf(t, text(t, given)))
	require.NoError(t, err)
	assert.Equal(t, participant.OwnerID, kept.RequestedBy.ID)
	assert.Equal(t, "chat/"+task.id, kept.Origin)
	asked := s.call(t, mira.ID, bottool.AskOwner, map[string]string{"question": "Today?"})
	require.False(t, asked.IsError, text(t, asked))
	waiting, err := s.hub.Tasks.Tasks(ctx, participant.OwnerID)
	require.NoError(t, err)
	assert.Equal(t, 1, waiting.Counts.Yours, "the question waits on the owner")
	s.end(t, mira.ID, task.id, "")
	s.idle(t, noor.ID)

	_, err = s.hub.Automations.Create(ctx, automation.Draft{
		Spec: automation.Spec{
			Bot: noor.ID, Schedule: &automation.Schedule{Every: automation.EveryMinutes, Interval: 15}, On: true,
			Allow: automation.Allow{Tools: []string{tasktool.GiveTask}},
		},
		Instruction: "Give mira the day's work.",
	})
	require.NoError(t, err)
	s.clock.advance(16 * time.Minute)
	require.NoError(t, s.hub.Automations.Fire(ctx))
	task = s.wake(t, noor.ID)
	arguments := map[string]string{"to": mira.ID, "title": "The day's work"}
	held := s.call(t, noor.ID, tasktool.GiveTask, arguments)
	require.True(t, held.IsError, "a firing is not the owner asking: %s", text(t, held))
	assert.Contains(t, text(t, held), "needs-grant")
	requests, err := s.hub.Messages.Requests(ctx)
	require.NoError(t, err)
	require.Len(t, requests, 1)
	assert.Equal(t, permission.ActionMailSend, requests[0].Action)
	assert.Equal(t, mira.ID, requests[0].Resource)

	require.NoError(t, s.hub.Messages.Grant(ctx, requests[0].ID))
	given = s.call(t, noor.ID, tasktool.GiveTask, arguments)
	require.False(t, given.IsError, text(t, given))
	kept, err = s.hub.Tasks.Task(ctx, mira.ID, taskOf(t, text(t, given)))
	require.NoError(t, err)
	assert.Equal(t, noor.ID, kept.RequestedBy.ID)
	s.end(t, noor.ID, task.id, "")
	s.idle(t, mira.ID)
}
