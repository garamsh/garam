package scenario_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/api/hubtool"
	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/automation"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/permission"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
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
// automation's firing waits for the owner to approve it; and that
// neither starts the bot that is given one.
func TestTasks_ASubscriptionBotWorksThemInItsOwnersChatAndAFiringIsHeld(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := beginWith(t, keepingTasks(cowork))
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
	kept, err := cowork.TaskRecords().Get(ctx, taskOf(t, text(t, given)))
	require.NoError(t, err)
	assert.Equal(t, participant.OwnerID, kept.RequestedBy)
	assert.Equal(t, "chat/"+task.id, kept.Origin)
	asked := s.call(t, mira.ID, hubtool.AskInChat, map[string]any{
		"kind": "choose", "question": "Today?", "choices": []map[string]string{{"label": "Yes"}},
	})
	require.False(t, asked.IsError, text(t, asked))
	waiting, err := s.hub.Cards.OpenCards(ctx)
	require.NoError(t, err)
	require.Len(t, waiting, 1, "the question waits on the owner")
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
	require.False(t, held.IsError, text(t, held))
	assert.Contains(t, text(t, held), `"state":"held"`, "a firing is not the owner asking")
	theirs := named(t, cowork, mira.ID)
	assert.Empty(t, onlyTitled(theirs, "The day's work"))

	page := app.WithHeldTasks(app.NewMessageService(s.hub.Messages), s.hub.HeldTasks)
	waits, err := page.HeldTasks(ctx)
	require.NoError(t, err)
	require.Len(t, waits, 1)
	assert.Equal(t, []string{noor.ID, mira.ID, "The day's work"}, []string{waits[0].Bot, waits[0].To, waits[0].Title})
	require.NoError(t, page.ApproveTask(ctx, waits[0].ID, true))
	theirs = named(t, cowork, mira.ID)
	done := onlyTitled(theirs, "The day's work")
	require.Len(t, done, 1)
	assert.Equal(t, noor.ID, done[0].RequestedBy)

	given = s.call(t, noor.ID, tasktool.GiveTask, arguments)
	require.False(t, given.IsError, text(t, given))
	taskOf(t, text(t, given))
	allowed, err := s.hub.Permissions.Principals(ctx, permission.ActionMailSend, mira.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{noor.ID}, allowed, "for good is the grant a held mail has")
	s.end(t, noor.ID, task.id, "")
	s.idle(t, mira.ID)
}

// TestTasks_ABotToldToCheckItsTasksIsNotAskedByItsOwner holds over the
// whole hub that what a bot gives another while it looks at its tasks,
// on the owner's press of Check tasks now, waits for the owner: what it
// reads then others wrote.
func TestTasks_ABotToldToCheckItsTasksIsNotAskedByItsOwner(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := beginWith(t, keepingTasks(cowork))
	ctx := t.Context()
	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	noor, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "noor", SOUL: "You help."})
	require.NoError(t, err)
	s.serve(t)
	page := app.WithHeldTasks(app.NewMessageService(s.hub.Messages), s.hub.HeldTasks)
	arguments := map[string]string{"to": noor.ID, "title": "Pay the bill"}

	_, err = page.CheckTasks(ctx, mira.ID, "Look at your tasks.")
	require.NoError(t, err)
	task := s.wake(t, mira.ID)
	given := s.call(t, mira.ID, tasktool.GiveTask, arguments)
	require.False(t, given.IsError, text(t, given))
	assert.Contains(t, text(t, given), `"state":"held"`)
	theirs := named(t, cowork, noor.ID)
	assert.Empty(t, theirs)
	s.end(t, mira.ID, task.id, "")

	_, err = page.SendMessage(ctx, mira.ID, "Have noor pay the bill.", "")
	require.NoError(t, err)
	task = s.wake(t, mira.ID)
	given = s.call(t, mira.ID, tasktool.GiveTask, arguments)
	taskOf(t, text(t, given))
	s.end(t, mira.ID, task.id, "")
}

// keepingTasks keeps the tasks of cowork in the hub, as the app does.
func keepingTasks(cowork *disk.Store) func(*app.HubParts) {
	return func(p *app.HubParts) {
		p.Cowork, p.Tasks, p.HeldTasks = cowork, cowork, cowork
		p.TaskRecords = cowork.TaskRecords()
	}
}

// named are the tasks kept that who is given or asked for.
func named(t *testing.T, cowork *disk.Store, who string) []personaltask.Task {
	t.Helper()
	all, unopened, err := cowork.TaskRecords().List(t.Context())
	require.NoError(t, err)
	require.Empty(t, unopened)
	return slices.DeleteFunc(all, func(k personaltask.Task) bool {
		return k.Assignee != who && k.RequestedBy != who
	})
}

func onlyTitled(all []personaltask.Task, title string) []personaltask.Task {
	return slices.DeleteFunc(all, func(k personaltask.Task) bool { return k.Title != title })
}

// TestTasks_AMeetingsStartIsNotTheOwnerAsking holds over the whole hub
// that a meeting a bot of an automation made wakes nobody, and that
// what a bot the owner's meeting woke gives another waits for the owner
// (garam#3306).
func TestTasks_AMeetingsStartIsNotTheOwnerAsking(t *testing.T) {
	cowork, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := beginWith(t, keepingTasks(cowork))
	ctx := t.Context()
	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	noor, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "noor", SOUL: "You help."})
	require.NoError(t, err)
	_, err = s.hub.Participants.SetEngine(ctx, noor.ID, "codex")
	require.NoError(t, err)
	s.serve(t)
	_, err = s.hub.Automations.Create(ctx, automation.Draft{
		Spec: automation.Spec{
			Bot: noor.ID, Schedule: &automation.Schedule{Every: automation.EveryMinutes, Interval: 15}, On: true,
			Allow: automation.Allow{Tools: []string{bottool.ScheduleMeeting}},
		},
		Instruction: "Plan the day.",
	})
	require.NoError(t, err)
	wakes := app.NewMeetingWakes(cowork, s.hub.Messages, s.hub.Participants, s.hub.WakeBarrier, s.clock.Now, place.ClockSleep)
	s.clock.advance(16 * time.Minute)
	require.NoError(t, s.hub.Automations.Fire(ctx))
	task := s.wake(t, noor.ID)
	planned := s.call(t, noor.ID, bottool.ScheduleMeeting, map[string]any{
		"name":  "Give noor the task Pay the bill",
		"start": s.clock.Now().Add(time.Minute).Format(time.RFC3339), "attendees": []string{mira.ID},
	})
	require.False(t, planned.IsError, text(t, planned))
	s.end(t, noor.ID, task.id, "")

	require.NoError(t, wakes.Sweep(ctx))
	s.clock.advance(2 * time.Minute)
	require.NoError(t, wakes.Sweep(ctx))
	said, err := s.hub.Messages.Conversation(ctx, participant.OwnerID, mira.ID)
	require.NoError(t, err)
	assert.Empty(t, said, "a bot's meeting wakes nobody")

	_, err = cowork.CreateNode(ctx, participant.OwnerID, document.NodeDraft{
		Name: "Bills", Type: document.NodeSchedule,
		Schedule: &document.Schedule{Start: s.clock.Now().Add(time.Minute), Attendees: []string{mira.ID}},
	})
	require.NoError(t, err)
	s.clock.advance(2 * time.Minute)
	require.NoError(t, wakes.Sweep(ctx))
	task = s.wake(t, mira.ID)
	assert.NotContains(t, task.content, "From: owner", "the line is garam's")
	woken, err := s.hub.Messages.Woken(ctx, mira.ID, task.id)
	require.NoError(t, err)
	assert.True(t, woken, "a meeting starts a woken turn")
	given := s.call(t, mira.ID, tasktool.GiveTask, map[string]string{"to": noor.ID, "title": "Pay the bill"})
	require.False(t, given.IsError, text(t, given))
	assert.Contains(t, text(t, given), `"state":"held"`)
	theirs := named(t, cowork, noor.ID)
	assert.Empty(t, theirs)

	own := s.call(t, mira.ID, tasktool.GiveTask, map[string]string{"to": "me", "title": "Read it"})
	require.False(t, own.IsError, text(t, own))
	kept, err := cowork.TaskRecords().Get(ctx, taskOf(t, text(t, own)))
	require.NoError(t, err)
	assert.Equal(t, mira.ID, kept.RequestedBy, "the owner asked for nothing")
	assert.Empty(t, kept.Origin)
	s.end(t, mira.ID, task.id, "")
}

// TestAutomations_ABotGivenItsEnginesKeySaysToStartItAgain holds that an
// automation held for a bot on a login says to start the bot again only
// once the bot was given a key its own engine runs on, and to check a
// key whose value is gone.
func TestAutomations_ABotGivenItsEnginesKeySaysToStartItAgain(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	s := beginWith(t, func(p *app.HubParts) { p.Values, p.EgressDir = &keyring{values: map[string]secret.Value{}}, dir })
	ctx := t.Context()
	mira, err := s.hub.Participants.CreateBot(ctx, participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	s.serve(t)
	a, err := s.hub.Automations.Create(ctx, automation.Draft{
		Spec:        automation.Spec{Bot: mira.ID, Schedule: &automation.Schedule{Every: automation.EveryMinutes, Interval: 15}, On: true},
		Instruction: "Plan the day.",
	})
	require.NoError(t, err)
	require.False(t, a.Status.Held, "a bot on a login runs it")
	assert.False(t, a.Status.Restart)

	for provider, restart := range map[secret.Provider]bool{secret.ProviderOpenAI: false, secret.ProviderAnthropic: true} {
		key, err := s.hub.Secrets.Add(ctx, secret.NewSecret{
			Name: string(provider), Kind: secret.KindModel, Provider: provider, Value: "sk-1", AllowedModels: []string{"a-model"},
		})
		require.NoError(t, err)
		require.NoError(t, s.hub.Secrets.Give(ctx, key.ID, mira.ID))
		a, err = s.hub.Automations.Get(ctx, a.ID)
		require.NoError(t, err)
		assert.Equal(t, restart, a.Status.Restart, provider)

		require.NoError(t, egresssocket.WriteModels(dir, mira.ID, []egresssocket.Model{{Provider: string(provider), Missing: egresssocket.MissingValue}}))
		a, err = s.hub.Automations.Get(ctx, a.ID)
		require.NoError(t, err)
		assert.False(t, a.Status.Restart, provider)
		assert.Equal(t, restart, a.Status.CheckKey, "%s: its value is gone", provider)
		require.NoError(t, s.hub.Secrets.TakeBack(ctx, key.ID, mira.ID))
	}
}
