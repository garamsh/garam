package bot_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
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

// A refusal of the request is no failure of the turn: it runs on to its end, and a garam that has no such
// request is not asked for the next turn either.
func TestDriver_AsksNoMoreWhereGaramRefusesTheHeldRequest(t *testing.T) {
	for status, asked := range map[int]int{http.StatusNotFound: 1, http.StatusConflict: 2} {
		g := startGaram(t)
		out := &logs{}
		source := chatBot(t, g, out)
		g.chat.watchStatuses = []int{status, status}
		driver := runDriverOn(t, startAdapter(t), driverBot(agentfake.Harness), source, &sleeps{}, out)
		g.chatPost(turn{id: "turn-1", sender: person, body: "ping"})
		require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return driver.Status().Completed == 1 && len(acked) == 1 }, stopSoon, time.Millisecond)
		g.chatPost(turn{id: "turn-2", sender: person, body: "and again"})
		require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, stopSoon, time.Millisecond)

		assert.Never(t, func() bool { return len(g.chatWatches()) > asked }, 200*time.Millisecond, 10*time.Millisecond, "status %d", status)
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
