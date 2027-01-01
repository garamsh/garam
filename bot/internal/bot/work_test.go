package bot_test

import (
	"context"
	"log/slog"
	"net/http"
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
		blind   bool
		takes   []string
	}{
		"an engine whose runs have ways":               {agentfake.Harness, false, []string{"given", "automation", "wait"}},
		"an adapter that cannot tell what a run left":  {agentfake.Harness, true, nil},
		"a body, which takes only what a person wrote": {"adam", false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			g := startGaram(t)
			p := startAdapter(t)
			release := agent.SpecRelease
			p.harness = c.harness
			p.release.Store(&release)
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
