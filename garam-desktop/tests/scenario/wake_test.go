package scenario_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

const wakeLine = "[From garam, not the owner]"

// beginIsolated is a hub whose daemon runs bots isolated, with a Cowork
// that holds tasks, and the bots mira and noor.
func beginIsolated(t *testing.T) (s *story, mira, noor participant.Participant) {
	t.Helper()
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	developer := false
	s = beginWith(t, func(p *app.HubParts) {
		p.Cowork, p.Tasks, p.HeldTasks = cowork, cowork, cowork
		p.Seats = developing{SeatPlace: p.Daemon, on: &developer}
	})
	mira, err = s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	noor, err = s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "noor", SOUL: "You help."})
	require.NoError(t, err)
	s.serve(t)
	return s, mira, noor
}

// TestWakes_ATaskABotGivesAnotherWakesIt holds that the hub wires who
// may wake (ADR-0450).
func TestWakes_ATaskABotGivesAnotherWakesIt(t *testing.T) {
	s, mira, noor := beginIsolated(t)
	s.chat(t, mira.ID, "Have noor ship it.")
	task := s.wake(t, mira.ID)
	given := s.call(t, mira.ID, tasktool.GiveTask, map[string]string{"to": noor.ID, "title": "Ship"})
	require.False(t, given.IsError, text(t, given))
	s.end(t, mira.ID, task.id, "")

	woken := s.wake(t, noor.ID)

	assert.Contains(t, woken.content, wakeLine)
}

// TestWakes_AHeldTaskWakesOnceTheOwnerApprovesIt holds that the hub
// tells of an approved task what may wake of it.
func TestWakes_AHeldTaskWakesOnceTheOwnerApprovesIt(t *testing.T) {
	s, mira, noor := beginIsolated(t)
	ctx := t.Context()
	// A bot whose engine takes an API key is one an automation fires.
	_, err := s.hub.Participants.SetEngine(ctx, noor.ID, "codex")
	require.NoError(t, err)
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
	task := s.wake(t, noor.ID)
	held := s.call(t, noor.ID, tasktool.GiveTask, map[string]string{"to": mira.ID, "title": "The day's work"})
	require.Contains(t, text(t, held), `"state":"held"`)
	s.end(t, noor.ID, task.id, "")
	s.idle(t, mira.ID)
	page := app.WithHeldTasks(app.NewMessageService(s.hub.Messages), s.hub.HeldTasks)
	waits, err := page.HeldTasks(ctx)
	require.NoError(t, err)
	require.Len(t, waits, 1)

	require.NoError(t, page.ApproveTask(ctx, waits[0].ID, false))

	s.deliver(t)
	assert.Contains(t, s.wake(t, mira.ID).content, wakeLine)
}
