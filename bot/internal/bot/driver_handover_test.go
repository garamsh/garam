package bot_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// told is an adapter whose tasks say and end what the test has them.
type told struct {
	mu     sync.Mutex
	spec   string // of the session, empty for none
	bodies map[string]string
	runs   []string // each task begun, in any session
	busy   int      // how often a task was given while another ran
	task   string   // the one that runs
	events []agent.Event
}

func (a *told) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	refuse := func(status int, code agent.Code) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(agent.ErrorBody{Error: code})
	}
	path := strings.TrimPrefix(r.URL.Path, agent.PathPrefix)
	switch {
	case path == "info":
		_ = json.NewEncoder(w).Encode(agent.Info{Harness: agentfake.Harness, SpecRelease: agent.SpecRelease})
	case r.Method == http.MethodPut:
		var spec json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&spec)
		switch a.spec {
		case "":
			a.spec, a.bodies, a.events = string(spec), map[string]string{}, nil
			w.WriteHeader(http.StatusCreated)
		case string(spec):
		default:
			refuse(http.StatusConflict, agent.CodeConflict)
			return
		}
		_, _ = w.Write([]byte("{}"))
	case a.spec == "":
		refuse(http.StatusNotFound, "not_found")
	case r.Method == http.MethodDelete:
		a.spec, a.task = "", ""
		w.WriteHeader(http.StatusNoContent)
	case strings.HasSuffix(path, "/tasks"):
		var task agent.TaskRequest
		_ = json.NewDecoder(r.Body).Decode(&task)
		body, _ := json.Marshal(task)
		held, known := a.bodies[task.ID]
		switch {
		case known && held != string(body):
			refuse(http.StatusConflict, agent.CodeConflict)
			return
		case !known && a.task != "":
			a.busy++
			refuse(http.StatusConflict, agent.CodeBusy)
			return
		case !known:
			a.bodies[task.ID], a.task, a.runs = string(body), task.ID, append(a.runs, task.ID)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("{}"))
	case strings.HasSuffix(path, "/events"):
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		if r.URL.Query().Get("wait") != "0" && len(a.events) <= after {
			a.mu.Unlock()
			time.Sleep(5 * time.Millisecond)
			a.mu.Lock()
		}
		page := agent.EventPage{Events: []agent.Event{}, Next: uint64(after)}
		if len(a.events) > after {
			page = agent.EventPage{Events: a.events[after:], Next: uint64(len(a.events))}
		}
		_ = json.NewEncoder(w).Encode(page)
	default:
		state := agent.SessionIdle
		if a.task != "" {
			state = agent.SessionWorking
		}
		_ = json.NewEncoder(w).Encode(agent.Session{State: state, Task: a.task})
	}
}

func (a *told) add(e agent.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e.Task, e.Seq = a.task, uint64(len(a.events)+1)
	a.events = append(a.events, e)
	if e.Type == agent.EventTaskDone {
		a.task = ""
	}
}

func (a *told) say(text string) { a.add(agent.Event{Type: agent.EventMessage, Text: text}) }

func (a *told) end(outcome agent.Outcome) {
	a.add(agent.Event{Type: agent.EventTaskDone, Outcome: outcome})
}

// gone is the end of the adapter, its session with it.
func (a *told) gone() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.spec, a.task = "", ""
}

// ran are the tasks begun, in order.
func (a *told) ran() []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]string{}, a.runs...)
}

func (a *told) runs1(id string) func() bool {
	return func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.task == id
	}
}

// handover is a Bot whose messages' records outlive the drivers that run one after another.
type handover struct {
	*testing.T
	adapter *told
	place   *adapterPlace
	inbox   string
	records *bot.MessageRecords
	tasks   *taskReports
	stop    func()
}

func newHandover(t *testing.T, messages ...string) *handover {
	h := &handover{T: t, adapter: &told{}, place: startAdapter(t), inbox: t.TempDir(), records: bot.NewMessageRecords(t.TempDir()), tasks: &taskReports{}}
	h.place.mu.Lock()
	h.place.adapter = h.adapter
	h.place.mu.Unlock()
	for _, id := range messages {
		h.give(id)
	}

	return h
}

func (h *handover) give(id string) {
	h.Helper()
	require.NoError(h, h.records.Create(id, time.Now()))
	writeFile(h.T, filepath.Join(h.inbox, id), "work on "+id)
}

// Environment notes that the task begins, as the daemon does as it is asked.
func (h *handover) Environment(_ context.Context, id string) (map[string]string, error) {
	return nil, h.records.Start(id, time.Now())
}

// start runs another driver in the last one's place, as a new host does.
func (h *handover) start(decl *v1alpha1.Bot, drain *bot.Drain) *bot.Driver {
	h.Helper()
	if h.stop != nil {
		h.stop()
	}
	waits := &sleeps{}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: decl, Place: h.place, Messages: bot.NewInbox(h.inbox, time.Millisecond, waits.sleep, nil), Records: h.records,
		Environments: h, Tasks: h.tasks, Drain: drain, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep,
		Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(h, err)
	ctx, cancel := context.WithCancel(h.Context())
	done := make(chan struct{})
	go func() { defer close(done); driver.Run(ctx) }()
	h.stop = func() { cancel(); <-done }
	h.Cleanup(h.stop)

	return driver
}

func (h *handover) record(id string) bot.MessageRecord {
	h.Helper()
	record, err := h.records.Get(id)
	require.NoError(h, err)

	return record
}

func (h *handover) eventually(is func() bool, why string) {
	h.Helper()
	require.Eventually(h, is, 5*time.Second, time.Millisecond, why)
}

func (h *handover) done(id string) func() bool {
	return func() bool { return h.record(id).Outcome != "" }
}

func TestDriver_AnAnswerGoesOnWithTheNextDriverWholeAndEndsOnce(t *testing.T) {
	other := driverBot(agentfake.Harness)
	other.Spec.Persona.Instructions = "Keep them long."
	model := driverBot(agentfake.Harness)
	model.Spec.Agent.WorkerModel = "another"
	for name, c := range map[string]struct {
		next *v1alpha1.Bot
		// meanwhile is what the task does while no driver runs.
		meanwhile, after func(a *told)
	}{
		"the same bot": {next: driverBot(agentfake.Harness)},
		"a bot of another definition, so another session": {next: other},
		"a bot of another model for its tasks":            {next: model},
		"it ended meanwhile": {next: driverBot(agentfake.Harness),
			meanwhile: func(a *told) { a.say("two"); a.say("three"); a.end(agent.OutcomeCompleted) }, after: func(*told) {}},
		"it ended meanwhile, and the bot is of another definition": {next: other,
			meanwhile: func(a *told) { a.say("two"); a.say("three"); a.end(agent.OutcomeCompleted) }, after: func(*told) {}},
	} {
		if c.meanwhile == nil {
			c.meanwhile = func(a *told) { a.say("two") }
			c.after = func(a *told) { a.say("three"); a.end(agent.OutcomeCompleted) }
		}
		t.Run(name, func(t *testing.T) {
			h := newHandover(t, "m1")
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(h.adapter.runs1("m1"), "the task begins")
			h.adapter.say("one")
			h.stop()
			c.meanwhile(h.adapter)
			assert.Equal(t, []string{"started Message"}, h.tasks.all(), "the first driver tells no end")
			h.give("a-newer")

			h.start(c.next, nil)
			h.eventually(func() bool { return len(h.tasks.all()) > 1 }, "the next driver takes the message")
			c.after(h.adapter)
			h.eventually(h.done("m1"), "the task's end is read")

			got := h.record("m1")
			assert.Equal(t, agent.OutcomeCompleted, got.Outcome)
			assert.Equal(t, "one\n\ntwo\n\nthree", got.Result)
			h.eventually(h.adapter.runs1("a-newer"), "the next message begins after, though its name comes before")
			assert.Equal(t, []string{"m1", "a-newer"}, h.adapter.ran())
			assert.Equal(t, []string{"started Message", "started Message", "ended done", "started Message"}, h.tasks.all())
			h.adapter.mu.Lock()
			defer h.adapter.mu.Unlock()
			assert.Contains(t, h.adapter.spec, c.next.Spec.Persona.Instructions, "the next message runs under what the bot is now")
		})
	}
}

func TestDriver_ASecondRunOfAMessageGoesOnWithTheNextDriver(t *testing.T) {
	h := newHandover(t, "m1")
	answerer(t, h.records, "m1", bot.RetryRun)
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.adapter.say("the limit is reached")
	h.adapter.end(agent.OutcomeFailed)
	h.eventually(h.adapter.runs1("retry1.m1"), "it runs again")
	h.adapter.say("one")

	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(func() bool { return len(h.tasks.all()) == 4 }, "the next driver takes the message")
	h.adapter.say("two")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m1"), "the second run's end is read")

	assert.Equal(t, "one\n\ntwo", h.record("m1").Result)
	assert.Equal(t, []string{"m1", "retry1.m1"}, h.adapter.ran())
}

// ended are the events a workspace's runner keeps of a task that ended.
func ended(run string, outcome agent.Outcome, said ...string) []agent.Event {
	events := []agent.Event{}
	for _, text := range said {
		events = append(events, agent.Event{Task: run, Type: agent.EventMessage, Text: text})
	}

	return append(events, agent.Event{Task: run, Type: agent.EventTaskDone, Outcome: outcome})
}

func TestDriver_ReadsTheEndThatAWorkspaceOfBeforeKeptAndRunsTheTaskNotAgain(t *testing.T) {
	for name, stays := range map[string]bool{"the driver is the next one": false, "the driver outlives the workspace": true} {
		t.Run(name, func(t *testing.T) {
			h := newHandover(t, "m1")
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(h.adapter.runs1("m1"), "the task begins")
			h.adapter.say("one")
			if !stays {
				h.stop()
			}
			kept, err := h.records.KeepEnd(ended("m1", agent.OutcomeCompleted, "one", "two"))
			require.NoError(t, err)
			require.True(t, kept)
			h.adapter.gone()
			if !stays {
				h.start(driverBot(agentfake.Harness), nil)
			}
			h.eventually(h.done("m1"), "the end is read")

			assert.Equal(t, "one\n\ntwo", h.record("m1").Result)
			assert.Equal(t, []string{"m1"}, h.adapter.ran())
			h.eventually(func() bool { events, err := h.records.EndOf("m1"); return err == nil && len(events) == 0 }, "it is kept no longer")
		})
	}
}

func TestMessageRecords_KeepTheEndOfARunWhoseMessageWaitsForItAlone(t *testing.T) {
	records := bot.NewMessageRecords(t.TempDir())
	for _, id := range []string{"begun", "waits", "done"} {
		require.NoError(t, records.Create(id, time.Now()))
	}
	require.NoError(t, records.Start("begun", time.Now()))
	require.NoError(t, records.Start("done", time.Now()))
	require.NoError(t, records.Finish("done", agent.OutcomeCompleted, "", time.Now()))
	for run, want := range map[string]bool{"begun": true, "retry1.begun": true, "waits": false, "done": false, "another": false} {
		kept, err := records.KeepEnd(ended(run, agent.OutcomeCompleted, "said"))
		require.NoError(t, err)
		assert.Equal(t, want, kept, run)
	}
	require.NoError(t, records.Remove("done"))
	events, err := records.EndOf("retry1.begun")
	if len(events) == 0 {
		events, err = records.EndOf("begun")
	}
	require.NoError(t, err)
	assert.NotEmpty(t, events, "the end of another message's run stays")
	require.NoError(t, records.Remove("begun"))
	for _, run := range records.RunsOf("begun") {
		events, err = records.EndOf(run)
		require.NoError(t, err)
		assert.Empty(t, events, "it goes with its message")
	}
}

// The runner of a workspace that is stopped over its login may keep the failure that the stop itself caused.
func TestDriver_AKeptFailureOfARunItsLoginsEndCutShortCountsAsTheStopDoes(t *testing.T) {
	for name, acted := range map[string]bool{"it called no tool, so it runs again": false, "it called a tool": true} {
		t.Run(name, func(t *testing.T) {
			h := newHandover(t, "m1")
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(h.adapter.runs1("m1"), "the task begins")
			h.stop()
			events := ended("m1", agent.OutcomeFailed, "one")
			if acted {
				require.NoError(t, h.records.Acted("m1"))
				events = append([]agent.Event{{Task: "m1", Type: agent.EventToolCall}}, events...)
			}
			_, err := h.records.KeepEnd(events)
			require.NoError(t, err)
			require.NoError(t, h.records.LoginStops())
			h.adapter.gone()

			h.start(driverBot(agentfake.Harness), nil)
			if acted {
				h.eventually(h.done("m1"), "the message ends")
				assert.True(t, h.record("m1").LoginEnded)
				assert.Equal(t, "one", h.record("m1").Result)
				assert.Equal(t, []string{"m1"}, h.adapter.ran())
				return
			}
			h.eventually(h.adapter.runs1("m1"), "it runs again")
			h.adapter.say("two")
			h.adapter.end(agent.OutcomeCompleted)
			h.eventually(h.done("m1"), "the message ends")
			assert.Equal(t, "two", h.record("m1").Result)
		})
	}
}

func TestDriver_ADrainedBotTakesUpTheMessageInHandAndNoOther(t *testing.T) {
	h := newHandover(t, "m1")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.give("a-newer")
	drain := &bot.Drain{}
	drain.Resume("m1")
	drain.Set(true)

	h.start(driverBot(agentfake.Harness), drain)
	h.eventually(func() bool { return len(h.tasks.all()) == 2 }, "the message in hand is taken up")
	h.adapter.say("one")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m1"), "its task ends")
	assert.Never(t, func() bool { return len(h.tasks.all()) > 3 }, 100*time.Millisecond, time.Millisecond, "no other is taken")
	assert.Equal(t, []string{"m1"}, h.adapter.ran())
	// The place says the same until it knows of the end.
	drain.Resume("m1")
	drain.Set(false)
	h.eventually(h.adapter.runs1("a-newer"), "the others are taken once the bot is started")
}

func TestDriver_ADrainedBotWhoseMessageInHandIsGoneTellsItsEnd(t *testing.T) {
	h := newHandover(t)
	drain := &bot.Drain{}
	drain.Resume("m1")
	drain.Set(true)
	h.start(driverBot(agentfake.Harness), drain)
	h.eventually(func() bool { return len(h.tasks.all()) == 1 }, "the task of a message that is not there is over")
	assert.Equal(t, []string{"ended cancelled"}, h.tasks.all())
	assert.Empty(t, h.adapter.ran())
	// One that comes after is no longer the one to resume.
	h.give("m1")
	time.Sleep(50 * time.Millisecond)
	assert.Empty(t, h.adapter.ran())
}

func TestDriver_AMessageWaitsWhileTheSessionOfAnotherSpecRunsATaskThatIsForgotten(t *testing.T) {
	h := newHandover(t, "m1")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.stop()
	require.NoError(t, h.records.Finish("m1", agent.OutcomeStopped, "", time.Now()))
	h.give("m2")

	other := driverBot(agentfake.Harness)
	other.Spec.Persona.Instructions = "Keep them long."
	h.start(other, nil)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []string{"m1"}, h.adapter.ran())
	assert.Empty(t, h.record("m2").Outcome, "it is not refused")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.adapter.runs1("m2"), "the next begins once the session's task ended")
	h.adapter.say("theirs")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m2"), "it ends")
	assert.Equal(t, "theirs", h.record("m2").Result)
	h.adapter.mu.Lock()
	defer h.adapter.mu.Unlock()
	assert.Zero(t, h.adapter.busy, "it is not given to the session of the other spec, which might take it")
}

func TestDriver_ReadsAPageOfEventsOfAnyLength(t *testing.T) {
	h := newHandover(t, "m1")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.stop()
	var said []string
	for i := range 40 {
		text := fmt.Sprint(i) + strings.Repeat("x", 8<<10)
		said = append(said, text)
		h.adapter.say(text)
	}
	h.adapter.end(agent.OutcomeCompleted)
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.done("m1"), "the end is read")
	assert.Equal(t, strings.Join(said, "\n\n"), h.record("m1").Result)
}
