package bot_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/bot"
)

// stopSoon is how long a person's stop may take to end a task: far under the 30 seconds after which
// garam and the connector end what still runs.
const stopSoon = 5 * time.Second

// The fake harness says one line of a held task and then no event at all, as a long command does.
func TestDriver_APersonsStopEndsATurnWhoseHarnessSaysNothing(t *testing.T) {
	g := startGaram(t)
	out := &logs{}
	source := chatBot(t, g, out)
	p := startAdapter(t)
	driver := runDriverOn(t, p, driverBot(agentfake.Harness), source, &sleeps{}, out)
	g.chatPost(turn{id: "turn-1", sender: person, body: agentfake.HoldText})
	require.Eventually(t, func() bool { s, ok := p.session(); return ok && s.Task != "" }, stopSoon, time.Millisecond)

	g.chatSet("turn-1", watchState{stop: true})

	require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, stopSoon, time.Millisecond)
	session, ok := p.session()
	require.True(t, ok)
	assert.Empty(t, session.Task, "the harness still runs the stopped task")
	// The next message goes on at once, in the same session.
	g.chatPost(turn{id: "turn-2", sender: person, body: "and again"})
	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 2 }, stopSoon, time.Millisecond)
	_, replies := g.chatRecord()
	assert.Equal(t, map[string]string{"turn-1": agentfake.HoldText, "turn-2": "and again"}, replies,
		"a stopped turn is answered with what the bot had said")
	assert.Equal(t, "claim-turn-1", g.chatWatches()[0].claim)
}

func TestDriver_ATurnWhoseChatWasDeletedIsStoppedAndNotAnswered(t *testing.T) {
	g := startGaram(t)
	out := &logs{}
	source := chatBot(t, g, out)
	driver := runDriverOn(t, startAdapter(t), driverBot(agentfake.Harness), source, &sleeps{}, out)
	g.chatPost(turn{id: "turn-1", sender: person, body: agentfake.HoldText})
	require.Eventually(t, func() bool { return len(g.chatWatches()) == 1 }, stopSoon, time.Millisecond)

	g.chatSet("turn-1", watchState{gone: true})

	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 1 }, stopSoon, time.Millisecond)
	assert.Equal(t, 1, driver.Status().Stopped)
	_, replies := g.chatRecord()
	assert.Empty(t, replies)
}

// A request that names what garam last said of `watched` is held, and one that does not is answered at
// once, so a process that forgot it would ask without end while a person watches.
func TestDriver_HoldsOneRequestOnTheTurnInHandAndNamesWhatItLastHeard(t *testing.T) {
	g := startGaram(t)
	out := &logs{}
	source := chatBot(t, g, out)
	waits := &sleeps{}
	driver := runDriverOn(t, startAdapter(t), driverBot(agentfake.Harness), source, waits, out)
	g.chatPost(turn{id: "turn-1", sender: person, body: agentfake.HoldText})
	require.Eventually(t, func() bool { return len(g.chatWatches()) == 1 }, stopSoon, time.Millisecond)

	g.chatSet("turn-1", watchState{watched: true})
	require.Eventually(t, func() bool { return len(g.chatWatches()) == 2 }, stopSoon, time.Millisecond)
	assert.Never(t, func() bool { return len(g.chatWatches()) > 2 }, 200*time.Millisecond, 10*time.Millisecond)
	assert.Equal(t, []watchAsked{{turn: "turn-1", claim: "claim-turn-1"}, {turn: "turn-1", claim: "claim-turn-1", watched: "true"}},
		g.chatWatches())
	assert.Contains(t, waits.recorded(), time.Second, "an answer is followed by the next request at once")

	g.chatSet("turn-1", watchState{watched: true, stop: true})
	require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, stopSoon, time.Millisecond)
	g.chatPost(turn{id: "turn-2", sender: person, body: "and again"})
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, stopSoon, time.Millisecond)
	for _, asked := range g.chatWatches()[2:] {
		assert.Equal(t, "turn-2", asked.turn, "a turn that ended is asked of")
	}
}

func TestDriver_AsksAgainForAStopAfterAFailure(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, hangUp} {
		g := startGaram(t)
		out := &logs{}
		source := chatBot(t, g, out)
		g.chat.watchStatuses = []int{status}
		waits := &sleeps{}
		driver := runDriverOn(t, startAdapter(t), driverBot(agentfake.Harness), source, waits, out)
		g.chatPost(turn{id: "turn-1", sender: person, body: agentfake.HoldText})
		require.Eventually(t, func() bool { return len(g.chatWatches()) == 2 }, stopSoon, time.Millisecond, "status %d", status)

		g.chatSet("turn-1", watchState{stop: true})

		require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, stopSoon, time.Millisecond, "status %d", status)
		if status == http.StatusTooManyRequests {
			assert.Contains(t, waits.recorded(), 7*time.Second, "garam's Retry-After is not waited")
		}
	}
}

// A refusal of the request is no failure of the turn: it runs on to its end. A garam that has no such
// request is asked none for an hour.
func TestDriver_AsksNoMoreWhereGaramRefusesTheHeldRequest(t *testing.T) {
	tests := []struct {
		name          string
		status        int
		after         time.Duration
		asksNextTurns bool
	}{
		{name: "a hand-out that is not the turn's", status: http.StatusConflict, asksNextTurns: true},
		{name: "a garam with no such request", status: http.StatusNotFound},
		{name: "an hour after it had none", status: http.StatusNotFound, after: time.Hour, asksNextTurns: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := startGaram(t)
			source := chatBot(t, g, &logs{})
			g.chat.watchStatuses = []int{tc.status}
			p := startAdapter(t)
			// The first turn waits until its request was refused.
			p.ending.Store(true)
			var passed atomic.Int64
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: driverBot(agentfake.Harness), Place: p, Messages: source, Sleep: (&sleeps{}).sleep,
				Now: func() time.Time { return time.Now().Add(time.Duration(passed.Load())) },
			})
			require.NoError(t, err)
			runUntilCleanup(t, driver)
			g.chatPost(turn{id: "turn-1", sender: person, body: "ping"})
			require.Eventually(t, func() bool { return len(g.chatWatches()) == 1 }, stopSoon, time.Millisecond)
			p.ending.Store(false)
			require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, stopSoon, time.Millisecond)
			assert.Len(t, g.chatWatches(), 1, "the refused turn is asked of again")

			passed.Store(int64(tc.after))
			g.chatPost(turn{id: "turn-2", sender: person, body: agentfake.HoldText})
			require.Eventually(t, func() bool { s, ok := p.session(); return ok && s.Task != "" }, stopSoon, time.Millisecond)

			if tc.asksNextTurns {
				require.Eventually(t, func() bool { return len(g.chatWatches()) == 2 }, stopSoon, time.Millisecond)
				return
			}
			assert.Never(t, func() bool { return len(g.chatWatches()) > 1 }, 200*time.Millisecond, 10*time.Millisecond)
		})
	}
}

// The turn waits for a process of the run before to end, and is stopped before the engine has it.
func TestDriver_APersonsStopWhileTheTurnWaitsGivesTheHarnessNothingAndSaysNothing(t *testing.T) {
	g := startGaram(t)
	out := &logs{}
	source := chatBot(t, g, out)
	p := startAdapter(t)
	p.ending.Store(true)
	driver := runDriverOn(t, p, driverBot(agentfake.Harness), source, &sleeps{}, out)
	g.chatPost(turn{id: "turn-1", sender: person, body: "ping"})
	require.Eventually(t, func() bool { return p.sawEnding.Load() > 0 }, stopSoon, time.Millisecond)

	g.chatSet("turn-1", watchState{stop: true})

	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 1 }, stopSoon, time.Millisecond)
	assert.Equal(t, 1, driver.Status().Stopped)
	assert.Empty(t, p.tasksGiven())
	_, replies := g.chatRecord()
	assert.Empty(t, replies)
}
