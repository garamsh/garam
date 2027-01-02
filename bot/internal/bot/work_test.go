package bot_test

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/bot"
)

// workBot is a Bot whose turns garam hands out and whose tasks the test ends.
type workBot struct {
	*testing.T
	garam   *garam
	place   *adapterPlace
	adapter *told
	out     *logs
	// ahead is how far the driver's clock is ahead of the real one.
	ahead atomic.Int64
	stop  func()
}

func newWorkBot(t *testing.T) *workBot {
	t.Helper()
	w := &workBot{T: t, garam: startGaram(t), place: startAdapter(t), adapter: &told{}, out: &logs{}}
	w.place.serveByWay()
	w.place.mu.Lock()
	w.place.adapter = w.adapter
	w.place.mu.Unlock()
	return w
}

// start runs another process of the Bot in the last one's place.
func (w *workBot) start() {
	w.Helper()
	if w.stop != nil {
		w.stop()
	}
	source := chatBot(w.T, w.garam, w.out)
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: w.place, Messages: source, Sleep: (&sleeps{}).sleep,
		Logger: slog.New(slog.NewTextHandler(w.out, nil)),
		Now:    func() time.Time { return time.Now().Add(time.Duration(w.ahead.Load())) },
	})
	require.NoError(w, err)
	source.Takes(driver.TakesWork)
	ctx, cancel := context.WithCancel(w.Context())
	done := make(chan struct{})
	go func() { defer close(done); driver.Run(ctx) }()
	w.stop = func() { cancel(); <-done }
	w.Cleanup(w.stop)
}

func (w *workBot) eventually(is func() bool, why string) {
	w.Helper()
	require.Eventually(w, is, 10*time.Second, time.Millisecond, why)
}

func (w *workBot) begins(answers ...beginning) {
	w.garam.mu.Lock()
	defer w.garam.mu.Unlock()
	w.garam.chat.begins = answers
}

func (w *workBot) began() []string {
	w.garam.mu.Lock()
	defer w.garam.mu.Unlock()
	return slices.Clone(w.garam.chat.began)
}

func (w *workBot) cut() []string {
	w.garam.mu.Lock()
	defer w.garam.mu.Unlock()
	return slices.Clone(w.garam.chat.cut)
}

var givenWork = turn{id: "turn-1", body: "2 things came", kind: "given", run: "run-1"}

// The way is opened as the run garam made, then garam is told, and then the engine starts.
func TestDriver_TellsGaramBeforeTheEngineStartsOnWorkNobodyTyped(t *testing.T) {
	for name, kind := range map[string]string{"given work": "given", "an automation": "automation", "the end of a wait": "wait"} {
		t.Run(name, func(t *testing.T) {
			w := newWorkBot(t)
			type seen struct{ ways, runs []string }
			var atBegin seen
			w.garam.mu.Lock()
			w.garam.chat.onBegin = func() { atBegin = seen{w.place.ran(), w.adapter.ran()} }
			w.garam.mu.Unlock()
			work := givenWork
			work.kind = kind
			w.garam.chatPost(work)
			w.start()
			w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
			assert.Equal(t, seen{[]string{"begin work-turn-1 true run-1"}, []string{}}, atBegin)
			assert.Equal(t, []string{"turn-1 claim-turn-1"}, w.began())

			w.adapter.say("done")
			w.adapter.end(agent.OutcomeCompleted)
			w.eventually(func() bool { acked, _ := w.garam.chatRecord(); return slices.Equal(acked, []string{"turn-1"}) }, "the turn is done with")
			_, replies := w.garam.chatRecord()
			assert.Equal(t, map[string]string{"turn-1": "done"}, replies)
			w.garam.mu.Lock()
			defer w.garam.mu.Unlock()
			assert.Equal(t, map[string]string{"turn-1": "claim-turn-1"}, w.garam.chat.claims)
		})
	}
}

func TestDriver_TellsGaramNothingOfAPersonsTurn(t *testing.T) {
	w := newWorkBot(t)
	w.garam.chatPost(turn{id: "turn-1", sender: person, body: "ping", run: "run-1"}, turn{id: "turn-2", sender: person, body: "ping", kind: "chat", outside: true})
	w.start()
	for _, id := range []string{"turn-1", "turn-2"} {
		w.eventually(w.adapter.runs1(id), "the engine starts")
		w.adapter.end(agent.OutcomeCompleted)
	}
	w.eventually(func() bool { acked, _ := w.garam.chatRecord(); return len(acked) == 2 }, "both are done with")
	assert.Empty(t, w.began())
	w.garam.mu.Lock()
	defer w.garam.mu.Unlock()
	assert.Empty(t, w.garam.chat.claims, "a person's turn is answered as before")
}

// Where garam says no, the engine never starts, the way ends, and the turn is neither answered nor
// acknowledged, so what it was for waits.
func TestDriver_StartsNoEngineWhereGaramSaysThatTheWorkMayNotBegin(t *testing.T) {
	for name, answer := range map[string]beginning{
		"it was stopped":                {stop: true},
		"it is gone":                    {gone: true},
		"it was handed out again":       {status: http.StatusConflict},
		"garam knows no such turn":      {status: http.StatusNotFound},
		"the bot may not any more":      {status: http.StatusForbidden},
		"garam takes it for a person's": {status: http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorkBot(t)
			w.begins(answer)
			w.garam.chatPost(givenWork)
			w.start()
			w.eventually(func() bool { return len(w.began()) > 0 }, "garam is told")
			w.eventually(func() bool { return len(w.place.ran()) >= 2 }, "the way ends")
			assert.Equal(t, []string{"begin work-turn-1 true run-1", "end"}, w.place.ran()[:2])
			// The fake hands it out again, as garam does one that did not begin.
			w.eventually(w.adapter.runs1("work-turn-1"), "handed out again, it begins")
			assert.Len(t, w.began(), 2)
			assert.Len(t, w.adapter.ran(), 1)
			acked, replies := w.garam.chatRecord()
			assert.Empty(t, acked)
			assert.Empty(t, replies)
		})
	}
}

// While garam does not answer, the turn is held with its way and asked of again, for the answer that was
// lost may have been that it began.
func TestDriver_StartsNoEngineUntilGaramAnswers(t *testing.T) {
	w := newWorkBot(t)
	w.begins(beginning{status: hangUp}, beginning{status: http.StatusServiceUnavailable}, beginning{status: http.StatusTooManyRequests})
	var atBegin atomic.Int32
	w.garam.mu.Lock()
	w.garam.chat.onBegin = func() { atBegin.Add(int32(len(w.adapter.ran()))) }
	w.garam.mu.Unlock()
	w.garam.chatPost(givenWork)
	w.start()
	w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
	assert.Zero(t, atBegin.Load(), "the engine started before garam answered")
	assert.Equal(t, slices.Repeat([]string{"turn-1 claim-turn-1"}, 4), w.began())
	assert.NotContains(t, w.place.ran(), "end")
}

// A process that dies at any point of the order leaves work that is done once or shown as cut off.
func TestDriver_WorkIsNeitherLostNorDoneTwiceWhereverAProcessDies(t *testing.T) {
	next := turn{id: "turn-2", sender: person, body: "ping"}
	t.Run("with its way open, before garam is told", func(t *testing.T) {
		w := newWorkBot(t)
		w.begins(slices.Repeat([]beginning{{status: http.StatusServiceUnavailable}}, 1000)...)
		w.garam.chatPost(givenWork)
		w.start()
		w.eventually(func() bool { return len(w.began()) > 0 }, "it has its way")
		w.stop()
		w.begins()
		w.start()
		w.eventually(w.adapter.runs1("work-turn-1"), "the next process begins it")
		assert.Len(t, w.adapter.ran(), 1)
		assert.Empty(t, w.cut())
	})
	t.Run("after garam was told, before the engine started", func(t *testing.T) {
		w := newWorkBot(t)
		w.garam.chatPost(givenWork, next)
		w.garam.mu.Lock()
		told := make(chan struct{})
		w.garam.chat.onBegin = func() { w.place.refuse.Store(true); w.place.server.CloseClientConnections(); close(told) }
		w.garam.mu.Unlock()
		w.start()
		<-told
		w.stop()
		w.place.refuse.Store(false)
		w.start()
		w.eventually(w.adapter.runs1("turn-2"), "the next process goes on with what comes after")
		assert.Equal(t, []string{"turn-2"}, w.adapter.ran())
		assert.Equal(t, []string{"turn-1"}, w.cut(), "garam shows it as cut off")
	})
	t.Run("while the engine works", func(t *testing.T) {
		w := newWorkBot(t)
		w.garam.chatPost(givenWork, next)
		w.start()
		w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
		w.stop()
		w.start()
		w.eventually(w.adapter.runs1("turn-2"), "the next process ends what was left and goes on")
		assert.Equal(t, []string{"work-turn-1", "turn-2"}, w.adapter.ran())
		assert.Equal(t, []string{"turn-1"}, w.cut())
		_, replies := w.garam.chatRecord()
		assert.NotContains(t, replies, "turn-1")
	})
	t.Run("the workspace starts again while the engine works", func(t *testing.T) {
		w := newWorkBot(t)
		w.garam.chatPost(givenWork, next)
		w.start()
		w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
		w.adapter.gone()
		w.eventually(w.adapter.runs1("turn-2"), "the process goes on with what comes after")
		assert.Equal(t, []string{"work-turn-1", "turn-2"}, w.adapter.ran(), "what began is not begun again")
		assert.Equal(t, []string{"turn-1"}, w.cut())
	})
	t.Run("the workspace starts again in a person's turn", func(t *testing.T) {
		w := newWorkBot(t)
		w.garam.chatPost(next)
		w.start()
		w.eventually(w.adapter.runs1("turn-2"), "the engine starts")
		w.adapter.gone()
		w.eventually(func() bool { return len(w.adapter.ran()) == 2 }, "a person's turn runs again, as before")
	})
}

// A stop, the hour's end and a deleted chat reach work that goes on.
func TestDriver_EndsWorkThatGaramSaysMayNotGoOn(t *testing.T) {
	w := newWorkBot(t)
	w.begins(beginning{}, beginning{status: hangUp}, beginning{stop: true})
	w.garam.chatPost(givenWork)
	w.start()
	w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
	time.Sleep(20 * time.Millisecond)
	assert.Len(t, w.began(), 1, "garam is not asked at each read")
	for asked := 2; asked <= 3; asked++ {
		w.ahead.Add(int64(31 * time.Second))
		w.eventually(func() bool { return len(w.began()) == asked }, "garam is asked whether it may go on")
	}
	w.eventually(func() bool { w.adapter.mu.Lock(); defer w.adapter.mu.Unlock(); return len(w.adapter.stopped) > 0 }, "the engine is told to stop")
	w.adapter.stoppedAs("work-turn-1")
	w.eventually(func() bool { acked, _ := w.garam.chatRecord(); return len(acked) == 1 }, "the turn is done with")
	_, replies := w.garam.chatRecord()
	assert.Empty(t, replies, "it said nothing, and who stopped it knows that it ended")
}

func TestChatSource_TakesWorkOnlyWhereEachRunHasAWayOfItsOwn(t *testing.T) {
	for name, c := range map[string]struct {
		harness string
		release string
		blind   bool
		takes   []string
	}{
		"an engine whose runs have ways":              {agentfake.Harness, agent.SpecRelease, false, []string{"given", "automation", "wait"}},
		"an adapter that cannot tell what a run left": {agentfake.Harness, agent.SpecRelease, true, nil},
		"a body that is told who speaks":              {"adam", agent.SpecRelease, false, []string{"given", "automation", "wait"}},
		"a body that cannot be told":                  {"adam", "0.23.0", false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			g := startGaram(t)
			p := startAdapter(t)
			p.harness = c.harness
			p.release.Store(&c.release)
			p.blind.Store(c.blind)
			source := chatBot(t, g, &logs{})
			driver, err := bot.NewDriver(bot.DriverConfig{Bot: driverBot(c.harness), Place: p, Messages: source,
				Sleep: (&sleeps{}).sleep, Logger: slog.New(slog.DiscardHandler)})
			require.NoError(t, err)
			source.Takes(driver.TakesWork)
			runUntilCleanup(t, driver)
			polled := func() [][]string { g.mu.Lock(); defer g.mu.Unlock(); return slices.Clone(g.chat.takes) }
			require.Eventually(t, func() bool { return len(polled()) > 1 }, 10*time.Second, time.Millisecond)
			assert.Equal(t, c.takes, polled()[0])
			assert.Equal(t, c.takes, polled()[1])
		})
	}
}

// What garam says of work is from garam, and only an automation's words are its maker's.
func TestChatSource_SaysWhoseWordsWorkIs(t *testing.T) {
	g := startGaram(t)
	p := startAdapter(t)
	runDriverOn(t, p, driverBot(agentfake.Harness), chatBot(t, g, &logs{}), &sleeps{}, &logs{})
	g.chatPost(givenWork, turn{id: "turn-2", sender: person, body: "the wait ended", kind: "wait"},
		turn{id: "turn-3", sender: person, body: "the daily round", kind: "automation"})
	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 3 }, 10*time.Second, time.Millisecond)
	var inputs []agent.Input
	for _, task := range p.tasksGiven() {
		inputs = append(inputs, task.Input...)
	}
	assert.Equal(t, []agent.Input{{From: "garam", Text: "2 things came"}, {From: "garam", Text: "the wait ended"},
		{From: person, Text: "the daily round"}}, inputs)
}

// Nobody waits in a chat for given work, so its silence is kept as it is.
func TestChatSource_AnswersGivenWorkThatSaidNothingWithNothing(t *testing.T) {
	w := newWorkBot(t)
	w.garam.chatPost(givenWork, turn{id: "turn-2", sender: person, body: "the daily round", kind: "automation"})
	w.start()
	for _, id := range []string{"work-turn-1", "work-turn-2"} {
		w.eventually(w.adapter.runs1(id), "the engine starts")
		w.adapter.end(agent.OutcomeCompleted)
	}
	w.eventually(func() bool { acked, _ := w.garam.chatRecord(); return len(acked) == 2 }, "both are done with")
	_, replies := w.garam.chatRecord()
	assert.Equal(t, map[string]string{"turn-1": "", "turn-2": "The task ended done without an answer."}, replies)
}

// A process that finds another turn's run in the session tells garam of its work only once the engine can
// start on it: what garam took for begun is handed out no more.
func TestDriver_TellsGaramNothingOfWorkThatWaitsForAnotherRun(t *testing.T) {
	w := newWorkBot(t)
	w.garam.chatPost(turn{id: "turn-0", sender: person, body: "ping", context: "chat-1"})
	w.start()
	w.eventually(w.adapter.runs1("turn-0"), "a person's turn runs")
	w.stop()
	// Its chat is deleted, so garam hands it out no more, while the engine works on.
	w.garam.chatDelete("chat-1")
	w.garam.chatPost(givenWork)
	w.start()
	w.eventually(func() bool {
		w.adapter.mu.Lock()
		defer w.adapter.mu.Unlock()
		return w.adapter.task == "turn-0" && w.adapter.read > 3
	}, "the next process reads on")
	w.ahead.Add(int64(31 * time.Second))
	w.adapter.mu.Lock()
	read := w.adapter.read
	w.adapter.mu.Unlock()
	w.eventually(func() bool { w.adapter.mu.Lock(); defer w.adapter.mu.Unlock(); return w.adapter.read > read+3 }, "and on")
	assert.Empty(t, w.began(), "garam was told of work that the engine was not given")

	w.stop()
	w.start()
	w.adapter.end(agent.OutcomeCompleted)
	w.eventually(w.adapter.runs1("work-turn-1"), "the work begins after it")
	assert.Equal(t, []string{"turn-1 claim-turn-1"}, w.began())
	assert.Empty(t, w.cut(), "it was not lost with the process that ended")
}

// Only what garam's chat handed out as work is ended by the next process, and its way with it.
func TestDriver_EndsOnlyTheWorkAnEarlierProcessLeft(t *testing.T) {
	t.Run("work, and its way", func(t *testing.T) {
		w := newWorkBot(t)
		w.garam.chatPost(givenWork)
		w.start()
		w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
		w.stop()
		before := len(w.place.ran())
		w.start()
		w.eventually(func() bool {
			w.adapter.mu.Lock()
			defer w.adapter.mu.Unlock()
			return slices.Equal(w.adapter.stopped, []string{"work-turn-1"})
		}, "it is stopped")
		assert.Equal(t, []string{"end"}, w.place.ran()[before:], "its way ends though no run follows")
	})
	t.Run("not a person's turn of such a name", func(t *testing.T) {
		w := newWorkBot(t)
		w.garam.chatPost(turn{id: "work-turn-1", sender: person, body: "ping"})
		w.start()
		w.eventually(func() bool { return len(w.adapter.ran()) == 1 }, "the engine starts")
		w.stop()
		w.adapter.mu.Lock()
		read := w.adapter.read
		w.adapter.mu.Unlock()
		w.start()
		w.eventually(func() bool { w.adapter.mu.Lock(); defer w.adapter.mu.Unlock(); return w.adapter.read > read+3 }, "the next process reads on")
		w.adapter.say("pong")
		w.adapter.end(agent.OutcomeCompleted)
		w.eventually(func() bool { acked, _ := w.garam.chatRecord(); return len(acked) == 1 }, "it goes on")
		_, replies := w.garam.chatRecord()
		assert.Equal(t, map[string]string{"work-turn-1": "pong"}, replies)
		assert.Empty(t, w.adapter.stopped)
	})
	t.Run("not a message put in as a file", func(t *testing.T) {
		h := newHandover(t, "work-1")
		h.start(driverBot(agentfake.Harness), nil)
		require.Eventually(t, h.adapter.runs1("work-1"), 10*time.Second, time.Millisecond)
		h.stop()
		require.NoError(t, os.Remove(filepath.Join(h.inbox, "work-1")))
		h.give("a-later-one")
		h.start(driverBot(agentfake.Harness), nil)
		require.Eventually(t, func() bool { h.adapter.mu.Lock(); defer h.adapter.mu.Unlock(); return h.adapter.read > 3 }, 10*time.Second, time.Millisecond)
		assert.Empty(t, h.adapter.stopped)
	})
}

// The adapter may be replaced by one that gives a run no way while a poll is open.
func TestDriver_LeavesWorkToAnAdapterWithoutWays(t *testing.T) {
	w := newWorkBot(t)
	w.garam.mu.Lock()
	w.garam.chat.delay = 300 * time.Millisecond
	w.garam.mu.Unlock()
	polled := func(times int) func() bool {
		return func() bool { w.garam.mu.Lock(); defer w.garam.mu.Unlock(); return len(w.garam.chat.takes) >= times }
	}
	w.garam.chatPost(givenWork)
	w.start()
	w.eventually(polled(1), "the poll is open")
	w.adapter.gone()
	w.adapter.mu.Lock()
	w.adapter.blind = true
	w.adapter.mu.Unlock()
	w.eventually(polled(2), "it polls again")
	assert.Empty(t, w.began())
	assert.Empty(t, w.adapter.ran())
	_, replies := w.garam.chatRecord()
	assert.Empty(t, replies)
	w.garam.mu.Lock()
	defer w.garam.mu.Unlock()
	assert.NotEmpty(t, w.garam.chat.takes[0])
	assert.Empty(t, w.garam.chat.takes[1], "it asks for no work any more")
}

// The end of a wait is a turn that a person waits for in their chat, or one that garam takes no empty
// answer to.
func TestChatSource_SaysThatAWaitEndedWithoutAWord(t *testing.T) {
	w := newWorkBot(t)
	w.garam.chatPost(turn{id: "turn-1", body: "the wait ended", kind: "wait"})
	w.start()
	w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
	w.adapter.end(agent.OutcomeCompleted)
	w.eventually(func() bool { acked, _ := w.garam.chatRecord(); return len(acked) == 1 }, "it is done with")
	_, replies := w.garam.chatRecord()
	assert.Equal(t, map[string]string{"turn-1": "The task ended done without an answer."}, replies)
}

// A question that is not answered holds the reading of the run up for a few seconds alone.
func TestDriver_ReadsOnWhereGaramIsSlowToSayWhetherWorkMayGoOn(t *testing.T) {
	w := newWorkBot(t)
	w.garam.chatPost(givenWork)
	w.start()
	w.eventually(w.adapter.runs1("work-turn-1"), "the engine starts")
	waiting, release := make(chan struct{}, 9), make(chan struct{})
	w.garam.mu.Lock()
	w.garam.chat.onBegin = func() { waiting <- struct{}{}; <-release }
	w.garam.mu.Unlock()
	defer close(release)
	w.ahead.Add(int64(31 * time.Second))
	<-waiting
	w.adapter.say("done")
	w.adapter.end(agent.OutcomeCompleted)
	asked := time.Now()
	w.eventually(func() bool { _, replies := w.garam.chatRecord(); return replies["turn-1"] == "done" }, "its end is read")
	assert.Less(t, time.Since(asked), 9*time.Second)
}

// What garam does not say of a turn nobody typed is read as the more careful of the two.
func TestChatSource_TakesATurnNobodyTypedForOneWithOutsideWordsUnlessGaramSaysNot(t *testing.T) {
	g := startGaram(t)
	source := chatBot(t, g, &logs{})
	source.Takes(func() bool { return true })
	for name, c := range map[string]struct {
		turn    turn
		outside bool
	}{
		"a person's, unsaid":     {turn{id: "turn-1", sender: person, body: "ping"}, false},
		"a person's, with some":  {turn{id: "turn-2", sender: person, body: "ping", outside: true}, true},
		"given, unsaid":          {turn{id: "turn-3", body: "2 things came", kind: "given"}, true},
		"given, with some":       {turn{id: "turn-4", body: "2 things came", kind: "given", outside: true}, true},
		"given, with none":       {turn{id: "turn-5", body: "2 things came", kind: "given", inside: true}, false},
		"an automation, unsaid":  {turn{id: "turn-6", sender: person, body: "the daily round", kind: "automation"}, true},
		"a wait's end, unsaid":   {turn{id: "turn-7", sender: person, body: "it ended", kind: "wait"}, true},
		"a later kind's, unsaid": {turn{id: "turn-8", body: "?", kind: "later"}, true},
	} {
		g.chatPost(c.turn)
		m, err := source.Next(t.Context())
		require.NoError(t, err)
		assert.Equal(t, c.outside, m.Content.(bot.Chat).Outside, name)
		require.NoError(t, source.Done(t.Context(), m, agent.OutcomeCompleted))
	}
}

// A person's stop reaches work at the next time garam is asked, so no read of the events waits past it.
func TestDriver_ReadsTheEventsOfWorkNoLongerThanUntilGaramIsAskedNext(t *testing.T) {
	waits := func(first turn) []string {
		w := newWorkBot(t)
		w.garam.chatPost(first)
		w.start()
		w.eventually(func() bool { return len(w.adapter.ran()) == 1 }, "the engine starts")
		w.adapter.mu.Lock()
		from := len(w.adapter.waits)
		w.adapter.mu.Unlock()
		w.ahead.Add(int64(28 * time.Second))
		w.eventually(func() bool { w.adapter.mu.Lock(); defer w.adapter.mu.Unlock(); return len(w.adapter.waits) > from+4 }, "the events are read")
		w.stop()
		return slices.Compact(w.adapter.waits[from+3:])
	}
	for _, wait := range waits(givenWork) {
		assert.Contains(t, []string{"1", "2"}, wait)
	}
	assert.Equal(t, []string{"50"}, waits(turn{id: "turn-1", sender: person, body: "ping"}))
}
