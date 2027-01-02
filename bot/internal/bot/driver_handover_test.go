package bot_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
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
	again  int      // how often a task it holds was given again as it holds it
	events []agent.Event
	// left has the task wait for what a run before left, and looks counts the reads that said so.
	left    bool
	looks   int
	stopped []string
	// blind has it say that it cannot tell what is left of a run.
	blind bool
	// read counts the reads of the events, and waits is how long each was to wait.
	read  int
	waits []string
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
		_ = json.NewEncoder(w).Encode(agent.Info{Harness: agentfake.Harness, SpecRelease: agent.SpecRelease, SeesLeft: !a.blind})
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
		case known:
			a.again++
		case !known && a.task != "":
			a.busy++
			refuse(http.StatusConflict, agent.CodeBusy)
			return
		case !known:
			a.bodies[task.ID], a.task, a.runs = string(body), task.ID, append(a.runs, task.ID)
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("{}"))
	case strings.HasSuffix(path, "/stop"):
		a.stopped = append(a.stopped, a.task)
		a.task = ""
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("{}"))
	case strings.HasSuffix(path, "/events"):
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		a.read, a.waits = a.read+1, append(a.waits, r.URL.Query().Get("wait"))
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
		if a.left {
			state = agent.SessionEnding
			a.looks++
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

// stoppedAs is the end of the task that was told to stop.
func (a *told) stoppedAs(task string) {
	a.mu.Lock()
	a.task = task
	a.mu.Unlock()
	a.end(agent.OutcomeStopped)
}

// gone is the end of the adapter, its session with it.
func (a *told) gone() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.spec, a.task = "", ""
}

func (a *told) opened() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.spec != ""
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
	kept    string // the folder of records
	records *bot.MessageRecords
	tasks   *taskReports
	// source stands in for the inbox where it is set.
	source bot.MessageSource
	// suggestions takes what the harness suggests, where a driver is given one.
	suggestions func(ctx context.Context, message, text string) error
	stops       *bot.Stops
	stop        func()
}

func newHandover(t *testing.T, messages ...string) *handover {
	kept := t.TempDir()
	h := &handover{T: t, adapter: &told{}, place: startAdapter(t), inbox: t.TempDir(), kept: kept, records: bot.NewMessageRecords(kept), tasks: &taskReports{}}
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
	source := h.source
	if source == nil {
		source = bot.NewInbox(h.inbox, time.Millisecond, waits.sleep, nil)
	}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: decl, Place: h.place, Messages: source, Records: h.records,
		Environments: h, Tasks: h.tasks, Suggestions: h.suggestions, Stops: h.stops, Drain: drain, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep,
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

// A task given while something of a run before is left waits at the adapter. The next driver gives it no
// way before it runs, and a stop of it reaches it there.
func TestDriver_ATaskThatWaitsForWhatIsLeftIsTheNextDriversToo(t *testing.T) {
	for name, stop := range map[string]bool{"it runs in the end": false, "it is stopped": true} {
		t.Run(name, func(t *testing.T) {
			h := newHandover(t, "m1")
			h.stops = &bot.Stops{}
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(func() bool { return len(h.adapter.ran()) == 1 }, "the task is given")
			h.stop()
			waits := func(left bool) {
				h.adapter.mu.Lock()
				defer h.adapter.mu.Unlock()
				h.adapter.left, h.adapter.looks = left, 0
			}
			waits(true)
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(func() bool {
				h.adapter.mu.Lock()
				defer h.adapter.mu.Unlock()
				return h.adapter.looks > 2
			}, "the next driver looks")
			require.Len(t, h.place.ran(), 1, "a run was begun while something was left")

			if stop {
				h.stops.Set([]string{"m1"})
				h.eventually(h.done("m1"), "the message ends")
				assert.Equal(t, agent.OutcomeStopped, h.record("m1").Outcome)
				h.adapter.mu.Lock()
				defer h.adapter.mu.Unlock()
				assert.Equal(t, []string{"m1"}, h.adapter.stopped)
				return
			}
			waits(false)
			h.eventually(func() bool { return len(h.place.ran()) == 2 }, "the run is begun")
			h.adapter.end(agent.OutcomeCompleted)
			h.eventually(h.done("m1"), "the task ends")
			assert.Equal(t, []string{"m1"}, h.adapter.ran())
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

// given reports whether the host kept that the adapter has run.
func given(h *handover, run string) bool {
	last, _ := os.ReadFile(filepath.Join(h.kept, ".given"))

	return string(last) == run
}

func TestDriver_AMessageSaysThatItsTaskRanAgainFromItsStart(t *testing.T) {
	for name, c := range map[string]struct {
		lost, anotherHost, want bool
		runs                    []string
	}{
		"its session is gone":                        {lost: true, want: true, runs: []string{"m1", "m1"}},
		"its session is gone, and its host is":       {lost: true, anotherHost: true, want: true, runs: []string{"m1", "m1"}},
		"the next host reads on in the same session": {anotherHost: true, runs: []string{"m1"}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHandover(t, "m1", "m2")
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(h.adapter.runs1("m1"), "the task begins")
			h.adapter.say("one")
			assert.False(t, h.record("m1").Restarted, "a first run is no run again")
			h.eventually(func() bool { return given(h, "m1") }, "its host keeps that it gave it")
			if c.anotherHost {
				h.stop()
			}
			if c.lost {
				h.adapter.gone()
			}
			if c.anotherHost {
				h.start(driverBot(agentfake.Harness), nil)
				h.eventually(func() bool { return len(h.tasks.all()) > 1 }, "the next driver takes the message")
			}
			h.eventually(func() bool { return len(h.adapter.ran()) == len(c.runs) && h.adapter.runs1("m1")() }, "the task runs")
			h.eventually(func() bool { return h.record("m1").Restarted == c.want }, "the message says so while it runs")
			h.adapter.end(agent.OutcomeCompleted)
			h.eventually(h.done("m1"), "the task ends")
			assert.Equal(t, c.want, h.record("m1").Restarted)

			h.eventually(h.adapter.runs1("m2"), "the next begins")
			h.adapter.end(agent.OutcomeCompleted)
			h.eventually(h.done("m2"), "and ends")
			assert.False(t, h.record("m2").Restarted, "the next message's run is its first")
			assert.Equal(t, append(c.runs, "m2"), h.adapter.ran())
		})
	}
}

func TestDriver_AFirstRunInANewSessionIsNoRunAgain(t *testing.T) {
	h := newHandover(t, "m1")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m1"), "it ends")
	h.adapter.gone()
	h.give("m2")
	h.eventually(h.adapter.runs1("m2"), "the next begins in another session")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m2"), "and ends")
	assert.False(t, h.record("m2").Restarted)
}

func TestDriver_ARunAtAnotherAccountIsNoRunAgainFromItsStart(t *testing.T) {
	h := newHandover(t, "m1")
	answerer(t, h.records, "m1", bot.RetryRun)
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.adapter.say("the limit is reached")
	h.adapter.end(agent.OutcomeFailed)
	h.eventually(h.adapter.runs1("retry1.m1"), "it runs again")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m1"), "it ends")
	assert.False(t, h.record("m1").Restarted)
}

// ended are the events a workspace's runner keeps of a task that ended.
func endOf(t *testing.T, records *bot.MessageRecords, run string) []agent.Event {
	t.Helper()
	events, err := records.EndOf(run)
	require.NoError(t, err)

	return events
}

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
			h.eventually(func() bool { return len(endOf(t, h.records, "m1")) == 0 }, "it is kept no longer")
		})
	}
}

func TestMessageRecords_KeepNoEndOfAMessageThatDoesNotWaitForIt(t *testing.T) {
	records := bot.NewMessageRecords(t.TempDir())
	for _, id := range []string{"begun", "waits", "done"} {
		require.NoError(t, records.Create(id, time.Now()))
	}
	require.NoError(t, records.Start("begun", time.Now()))
	require.NoError(t, records.Start("done", time.Now()))
	require.NoError(t, records.Finish("done", agent.OutcomeCompleted, "", time.Now()))
	for run, want := range map[string]bool{"begun": true, "retry1.begun": true, "waits": false, "done": false} {
		kept, err := records.KeepEnd(ended(run, agent.OutcomeCompleted, "said"))
		require.NoError(t, err)
		assert.Equal(t, want, kept, run)
	}
	require.NoError(t, records.Remove("done"))
	assert.NotEmpty(t, append(endOf(t, records, "retry1.begun"), endOf(t, records, "begun")...), "the end of another message's run stays")
	require.NoError(t, records.Remove("begun"))
	for _, run := range records.RunsOf("begun") {
		assert.Empty(t, endOf(t, records, run), "it goes with its message")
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
	assert.Zero(t, h.record("m2").StartedAt, "nothing is asked of it while another runs, which begins its turn (MSG-20)")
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

// turns is a controller's source that hands out what the test sends, and keeps the answers.
type turns struct {
	sent    chan bot.Message
	mu      sync.Mutex
	answers map[string]string
}

func newTurns() *turns { return &turns{sent: make(chan bot.Message, 4), answers: map[string]string{}} }

func (s *turns) send(id string) {
	s.sent <- bot.Message{ID: id, Content: bot.Chat{Sender: "ada", Body: "work on " + id}}
}

func (s *turns) Next(ctx context.Context) (bot.Message, error) {
	select {
	case m := <-s.sent:
		return m, nil
	case <-ctx.Done():
		return bot.Message{}, ctx.Err()
	}
}

func (*turns) Done(context.Context, bot.Message, agent.Outcome) error { return nil }

func (s *turns) Answer(_ context.Context, m bot.Message, end bot.Ended) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[m.ID] += string(end.Outcome) + ": " + end.Said

	return nil
}

func (s *turns) answer(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.answers[id]
}

// garam leaves a message for a while to the process it gave it, so another comes first after a restart.
func TestDriver_TheMessageInHandRunsOnceWhereGaramGivesAnotherFirst(t *testing.T) {
	other := driverBot(agentfake.Harness)
	other.Spec.Persona.Instructions = "Keep them long."
	for spec, next := range map[string]*v1alpha1.Bot{"the same session": driverBot(agentfake.Harness), "a session of another spec": other} {
		t.Run(spec, func(t *testing.T) {
			h, chat := newHandover(t), newTurns()
			h.source = chat
			chat.send("in-hand")
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(h.adapter.runs1("in-hand"), "the task begins")
			h.adapter.say("one")
			h.stop()

			chat.send("another")
			h.start(next, nil)
			h.eventually(func() bool { return len(h.tasks.all()) == 2 }, "the other is taken")
			h.adapter.say("two")
			h.adapter.add(agent.Event{Type: agent.EventToolCall, Call: &agent.ToolCall{ID: "c", Name: "Write"}})
			h.adapter.end(agent.OutcomeFailed)
			h.eventually(h.adapter.runs1("another"), "the other begins once the task in hand has ended")
			h.adapter.say("theirs")
			h.adapter.end(agent.OutcomeCompleted)
			chat.send("in-hand")
			h.eventually(func() bool { return chat.answer("in-hand") != "" }, "its message comes again")

			assert.Equal(t, "failed: one\n\ntwo", chat.answer("in-hand"))
			assert.Equal(t, "completed: theirs", chat.answer("another"))
			assert.Equal(t, []string{"in-hand", "another"}, h.adapter.ran(), "neither runs twice")
		})
	}
}

func TestDriver_TheEndOfTheMessageInHandOutlivesTheHostThatOpenedAnotherSession(t *testing.T) {
	h, chat := newHandover(t), newTurns()
	h.source = chat
	other := driverBot(agentfake.Harness)
	other.Spec.Persona.Instructions = "Keep them long."
	chat.send("in-hand")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("in-hand"), "the task begins")
	h.stop()
	h.adapter.say("one")
	h.adapter.add(agent.Event{Type: agent.EventToolCall, Call: &agent.ToolCall{ID: "c", Name: "Write"}})
	h.adapter.end(agent.OutcomeFailed)

	chat.send("another")
	h.start(other, nil)
	h.eventually(h.adapter.runs1("another"), "the other begins in a session of its own")
	h.stop()
	h.adapter.end(agent.OutcomeCompleted)
	// A workspace that ended meanwhile kept the other's end too.
	_, err := h.records.KeepEnd(ended("another", agent.OutcomeCompleted, "theirs"))
	require.NoError(t, err)
	h.adapter.gone()
	h.start(other, nil)
	chat.send("in-hand")
	h.eventually(func() bool { return chat.answer("in-hand") != "" }, "its message comes again")
	chat.send("another")
	h.eventually(func() bool { return chat.answer("another") != "" }, "so does the other")
	assert.Equal(t, "failed: one", chat.answer("in-hand"))
	assert.Equal(t, "completed: theirs", chat.answer("another"))
	assert.Equal(t, []string{"in-hand", "another"}, h.adapter.ran(), "neither runs twice")
}

func TestDriver_WaitsForAnEndThatCannotBeReadForAWhile(t *testing.T) {
	h, dir := newHandover(t), t.TempDir()
	h.records = bot.NewMessageRecords(dir)
	h.give("m1")
	require.NoError(t, h.records.Start("m1", time.Now()))
	_, err := h.records.KeepEnd(ended("m1", agent.OutcomeCompleted, "one"))
	require.NoError(t, err)
	kept := filepath.Join(dir, ".end")
	require.NoError(t, os.Rename(kept, kept+"s"))
	// A link to itself cannot be read, and a rename replaces it at once: the driver never finds no file, which
	// would tell it that no end was kept.
	require.NoError(t, os.Symlink(filepath.Base(kept), kept))
	inbox := h.inbox
	h.inbox = t.TempDir()
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.opened, "a session that shows nothing of it is there")
	h.inbox = inbox
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(func() bool { return len(h.tasks.all()) > 0 }, "the message is taken")
	time.Sleep(50 * time.Millisecond)
	_, err = os.Readlink(kept)
	require.NoError(t, err, "what cannot be read is not dropped")
	require.NoError(t, os.Rename(kept+"s", kept))
	h.eventually(h.done("m1"), "it is read once it can be")
	assert.Equal(t, "one", h.record("m1").Result)
	assert.Empty(t, h.adapter.ran())
}

func TestMessageRecords_TakeLeavesNoTextOfItsMessageAlone(t *testing.T) {
	dir := t.TempDir()
	records := bot.NewMessageRecords(dir)
	for _, id := range []string{"a", "a.1", "b"} {
		require.NoError(t, records.Create(id, time.Now()))
		writeFile(t, filepath.Join(dir, id+".json"), `{"result":"what `+id)
		_, err := records.Get(id)
		require.NoError(t, err)
	}
	require.NoError(t, records.Take("a"))
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	var aside []string
	for _, file := range files {
		if strings.HasSuffix(file.Name(), ".broken") {
			raw, err := os.ReadFile(filepath.Join(dir, file.Name()))
			require.NoError(t, err)
			aside = append(aside, string(raw))
		}
	}
	assert.ElementsMatch(t, []string{`{"result":"what a.1`, `{"result":"what b`}, aside)
}

func TestMessageRecords_KeepTheEndsOfTheLastRunsAlone(t *testing.T) {
	records := bot.NewMessageRecords(t.TempDir())
	for _, run := range []string{"1", "2", "3", "4", "2", "5"} {
		_, err := records.KeepEnd(ended(run, agent.OutcomeCompleted, "said"))
		require.NoError(t, err)
	}
	for run, stays := range map[string]bool{"1": false, "2": true, "3": true, "4": true, "5": true} {
		assert.Equal(t, stays, len(endOf(t, records, run)) == 2, run)
	}
}

// The session shows a task for as long as it lasts, and its workspace may keep the end once more.
func TestMessageRecords_KeepNoEndAgainOfAMessageThatWasToldOrForgotten(t *testing.T) {
	dir := t.TempDir()
	records := bot.NewMessageRecords(dir)
	require.NoError(t, records.Create("taken", time.Now()))
	require.NoError(t, records.Start("taken", time.Now()))
	require.NoError(t, records.Finish("taken", agent.OutcomeCompleted, "said", time.Now()))
	require.NoError(t, records.Take("taken"))
	require.NoError(t, records.Finish("turn", agent.OutcomeCompleted, "said", time.Now()))
	require.NoError(t, records.ForgetEnds("deleted"))
	records = bot.NewMessageRecords(dir)
	for run, keeps := range map[string]bool{"taken": false, "turn": false, "deleted": false, "next": true} {
		kept, err := records.KeepEnd(ended(run, agent.OutcomeCompleted, "said"))
		require.NoError(t, err)
		assert.Equal(t, keeps, kept, run)
		assert.Equal(t, keeps, len(endOf(t, records, run)) > 0, run)
	}
}

func TestDriver_AControllersMessageEndsFromWhatAWorkspaceOfBeforeKept(t *testing.T) {
	h, chat := newHandover(t), newTurns()
	h.source = chat
	kept, err := h.records.KeepEnd(ended("in-hand", agent.OutcomeCompleted, "one"))
	require.NoError(t, err)
	require.True(t, kept, "the place holds no record of a controller's message")
	h.start(driverBot(agentfake.Harness), nil)
	chat.send("another")
	h.eventually(h.adapter.runs1("another"), "the other begins")
	h.adapter.end(agent.OutcomeCompleted)
	chat.send("in-hand")
	h.eventually(func() bool { return chat.answer("in-hand") != "" }, "its message comes again")
	assert.Equal(t, "completed: one", chat.answer("in-hand"))
	assert.Equal(t, []string{"another"}, h.adapter.ran())
	h.eventually(func() bool { return len(endOf(t, h.records, "in-hand")) == 0 }, "it is kept no longer")
}

func TestDriver_AnInboxFileOfANameUsedBeforeRunsThoughASessionOfBeforeEndedOneOfItsName(t *testing.T) {
	h := newHandover(t, "m1")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the task begins")
	h.stop()
	h.adapter.end(agent.OutcomeCompleted)
	require.NoError(t, h.records.Remove("m1"))
	require.NoError(t, os.Remove(filepath.Join(h.inbox, "m1")))
	h.give("m2")
	other := driverBot(agentfake.Harness)
	other.Spec.Persona.Instructions = "Keep them long."
	h.start(other, nil)
	h.eventually(h.adapter.runs1("m2"), "the next begins in a session of the other spec")
	writeFile(t, filepath.Join(h.inbox, "m1"), "work anew")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.adapter.runs1("m1"), "the file's task begins")
	assert.Equal(t, []string{"m1", "m2", "m1"}, h.adapter.ran())
}

func TestDriver_FilesThatCannotBeReadHoldUpNoMessage(t *testing.T) {
	h, dir := newHandover(t), t.TempDir()
	h.records = bot.NewMessageRecords(dir)
	h.give("broken")
	h.give("m1")
	require.NoError(t, h.records.Start("broken", time.Now()))
	for _, name := range []string{"broken.json", ".end"} {
		writeFile(t, filepath.Join(dir, name), `{"id":"bro`)
	}
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("m1"), "the next message begins")
	assert.Equal(t, agent.OutcomeFailed, h.record("broken").Outcome, "its client sees its end")
	assert.NoFileExists(t, filepath.Join(h.inbox, "broken"))
	assert.NoFileExists(t, filepath.Join(dir, ".end"))
	aside, err := filepath.Glob(filepath.Join(dir, ".broken.*.broken"))
	require.NoError(t, err)
	require.Len(t, aside, 1)
	kept, err := os.ReadFile(aside[0])
	require.NoError(t, err)
	assert.Equal(t, `{"id":"bro`, string(kept))
	assert.Equal(t, []string{"m1"}, h.adapter.ran())
}

func TestMessageRecords_DropTheEndOfATurnOnceAConversationIsForgotten(t *testing.T) {
	records := bot.NewMessageRecords(t.TempDir())
	require.NoError(t, records.ForgetEnds(""))
	require.NoError(t, records.Create("m1", time.Now()))
	require.NoError(t, records.Start("m1", time.Now()))
	for run, stays := range map[string]bool{"m1": true, "turn": false} {
		_, err := records.KeepEnd(ended(run, agent.OutcomeCompleted, "said"))
		require.NoError(t, err)
		require.NoError(t, records.ForgetEnds(""))
		assert.Equal(t, stays, len(endOf(t, records, run)) > 0, run)
	}

	_, err := records.KeepEnd(ended("turn", agent.OutcomeCompleted, "said"))
	require.NoError(t, err)
	p, turns, waits := startAdapter(t), newTurns(), &sleeps{}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: turns, Records: records, Sleep: waits.sleep, Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	require.Eventually(t, func() bool { _, ok := p.session(); return ok }, 5*time.Second, time.Millisecond)
	require.NoError(t, driver.ForgetConversation(t.Context(), oneChat))
	assert.Empty(t, endOf(t, records, "turn"), "a chat deleted at the Bot leaves nothing it said")

	turns.send("in-session")
	require.Eventually(t, func() bool { return turns.answer("in-session") != "" }, 5*time.Second, time.Millisecond)
	dir := t.TempDir()
	next, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: newTurns(), Records: bot.NewMessageRecords(dir), Sleep: waits.sleep, Logger: slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)
	runUntilCleanup(t, next)
	require.Eventually(t, func() bool { return next.ForgetConversation(t.Context(), oneChat) == nil }, 5*time.Second, time.Millisecond)
	kept, err := bot.NewMessageRecords(dir).KeepEnd(ended("in-session", agent.OutcomeCompleted, "said"))
	require.NoError(t, err)
	assert.False(t, kept, "nor does the session, whose workspace keeps its last task's end")
}

func TestDriver_GivesATurnAgainThatAnEarlierOneGaveWithAnotherAnswerToSuggest(t *testing.T) {
	h := newHandover(t, "task-1")
	require.NoError(t, h.records.AsksSuggestion("task-1"))
	h.suggestions = func(context.Context, string, string) error { return nil }
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(h.adapter.runs1("task-1"), "the first driver gives the task")

	// The next one asks for no suggestion, so its request differs in that alone. It finds the session
	// saying it runs nothing, so it gives the task again.
	h.adapter.mu.Lock()
	h.adapter.task = ""
	h.adapter.mu.Unlock()
	h.suggestions = nil
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(func() bool {
		h.adapter.mu.Lock()
		defer h.adapter.mu.Unlock()
		return h.adapter.again == 1
	}, "the adapter takes the task as it holds it")
	h.adapter.mu.Lock()
	h.adapter.task = "task-1"
	h.adapter.mu.Unlock()
	h.adapter.say("done")
	h.adapter.end(agent.OutcomeCompleted)

	h.eventually(h.done("task-1"), "the message ends")
	assert.Equal(t, agent.OutcomeCompleted, h.record("task-1").Outcome)
	assert.Len(t, h.adapter.ran(), 1)
}

func TestDriver_DropsASuggestionThatHoldsWhatCannotBeSeen(t *testing.T) {
	for name, c := range map[string]struct {
		text   string
		handed []string
	}{
		"one that shows":     {text: "run the tests", handed: []string{"run the tests"}},
		"a zero width space": {text: "run the\u200b tests"},
		"a Hangul filler":    {text: "run \u3164"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHandover(t, "task-1")
			require.NoError(t, h.records.AsksSuggestion("task-1"))
			var mu sync.Mutex
			var handed []string
			h.suggestions = func(_ context.Context, _, text string) error {
				mu.Lock()
				defer mu.Unlock()
				handed = append(handed, text)
				return nil
			}
			h.start(driverBot(agentfake.Harness), nil)
			h.eventually(h.adapter.runs1("task-1"), "the driver gives the task")

			h.adapter.add(agent.Event{Type: agent.EventSuggestion, Text: c.text})
			h.adapter.end(agent.OutcomeCompleted)

			h.eventually(h.done("task-1"), "the message ends")
			mu.Lock()
			defer mu.Unlock()
			assert.Equal(t, c.handed, handed)
		})
	}
}
