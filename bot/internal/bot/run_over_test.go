package bot_test

import (
	"context"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/bot"
)

const (
	firstRun  = `{"run":"run-1"}`
	secondRun = `{"run":"run-2"}`
)

// ends has c say that the run of body stands no more, its workspace stopped with it where off is set.
func (c *trustingConnector) ends(body string, off bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.over, c.off = map[string]bool{body: true}, off
}

// told is whether the connector was last told that the way it refused has ended.
func (c *trustingConnector) told() bool {
	asked := c.asked()
	n := len(asked)
	return n > 1 && strings.HasPrefix(asked[n-2], "PUT ") && asked[n-1] == "DELETE "+strings.TrimPrefix(asked[n-2], "PUT ")
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func TestWorkspace_IsServedWithoutTheWayOfARunThatStandsNoMore(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	c.ends(firstRun, false)

	require.ErrorIs(t, w.BeginRun(t.Context(), "one", "run-1", true), bot.ErrRunOver)
	assert.True(t, isClosed(w.RunOver()))
	require.ErrorIs(t, w.BeginRun(t.Context(), "one", "run-1", true), bot.ErrRunOver)
	assert.Len(t, c.asked(), 2, "a way refused for good is asked for again")
	w.Redialled()
	waits := len(c.slept.recorded())
	time.Sleep(50 * time.Millisecond)
	assert.LessOrEqual(t, len(c.slept.recorded())-waits, 1, "nothing is due of it")
	w.Rewrite()
	require.Eventually(t, func() bool { return len(c.recorded()) > 3 }, 10*time.Second, 5*time.Millisecond, "its other tokens are written on")
	_, ready := w.Session()
	assert.True(t, ready)
	assert.Len(t, c.asked(), 2)

	w.EndRun(t.Context())
	assert.False(t, isClosed(w.RunOver()), "the run in hand is none")
	assert.True(t, c.told(), "%v", c.asked())
	require.NoError(t, w.BeginRun(t.Context(), "two", "run-2", true))
	assert.False(t, isClosed(w.RunOver()))
	assert.Contains(t, writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
}

// A task handed out again as another run has nothing of the one before.
func TestWorkspace_BeginsTheNextRunOfATaskWhoseRunStandsNoMore(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	c.ends(firstRun, false)
	require.ErrorIs(t, w.BeginRun(t.Context(), "one", "run-1", true), bot.ErrRunOver)

	require.NoError(t, w.BeginRun(t.Context(), "one", "run-2", true))

	assert.False(t, isClosed(w.RunOver()))
}

// ranPlace is a Workspace at c whose adapter is at's, which is not there while c has the workspace stopped.
type ranPlace struct {
	*bot.Workspace
	c  *trustingConnector
	at *adapterPlace
}

func (p *ranPlace) Dial(ctx context.Context) (net.Conn, error) {
	p.c.mu.Lock()
	off := p.c.off
	p.c.mu.Unlock()
	if off {
		return p.Workspace.Dial(ctx)
	}
	return p.at.Dial(ctx)
}

func (p *ranPlace) AdapterTokens() (string, string) { return p.at.AdapterTokens() }

func (p *ranPlace) Rewrite() {
	p.at.Rewrite()
	p.Workspace.Rewrite()
}

// runAtWorkspace runs a Driver at a Workspace, whose ways' tokens live life seconds, on the turns of a garam.
func runAtWorkspace(t *testing.T, life int64) (*garam, *ranPlace, *bot.Driver, *logs) {
	t.Helper()
	g, out := startGaram(t), &logs{}
	source := chatBot(t, g, out)
	connector, at := &trustingConnector{life: life}, startAdapter(t)
	at.serveByWay()
	place := &ranPlace{Workspace: startWays(t, connector), c: connector, at: at}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: place, Messages: source, Sleep: (&sleeps{}).sleep,
		Logger: slog.New(slog.NewTextHandler(out, nil)),
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	return g, place, driver, out
}

// A run that garam ended before its message was given is none the engine is given.
func TestDriver_GivesNoMessageOfARunThatStandsNoMore(t *testing.T) {
	g, place, driver, out := runAtWorkspace(t, 0)
	place.c.ends(firstRun, false)

	g.chatPost(turn{id: "turn-1", sender: person, body: "ping", run: "run-1"}, turn{id: "turn-2", sender: person, body: "ping", run: "run-2"})

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 10*time.Second, time.Millisecond)
	assert.Equal(t, 1, driver.Status().Stopped)
	given := place.at.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, "turn-2", given[0].ID)
	assert.NotContains(t, out.String(), "session not driven")
}

// A run that garam ended while its message was at the engine: the message ends as a stopped one and is not given
// again, whatever became of the workspace, and the next is taken.
func TestDriver_EndsTheMessageOfARunThatStandsNoMore(t *testing.T) {
	for name, c := range map[string]struct {
		life int64
		ends func(t *testing.T, p *ranPlace)
	}{
		"its workspace was stopped": {0, func(_ *testing.T, p *ranPlace) {
			p.c.ends(firstRun, true)
			p.at.restart("restarted-adapter-token-0123456789abcdef")
		}},
		"its engine goes on": {1, func(_ *testing.T, p *ranPlace) { p.c.ends(firstRun, false) }},
		"its engine goes on past a break": {1, func(t *testing.T, p *ranPlace) {
			p.at.refuse.Store(true)
			p.at.breakHeldRead()
			p.c.ends(firstRun, false)
			require.Eventually(t, func() bool { return isClosed(p.RunOver()) }, 10*time.Second, time.Millisecond)
			p.at.refuse.Store(false)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			g, place, driver, _ := runAtWorkspace(t, c.life)
			connector, at := place.c, place.at
			g.chatPost(turn{id: "turn-1", sender: person, body: agentfake.HoldText, run: "run-1"})
			require.Eventually(t, taskRunning(at, "turn-1"), 10*time.Second, time.Millisecond)

			c.ends(t, place)

			require.Eventually(t, func() bool { return driver.Status().Stopped == 1 }, 20*time.Second, time.Millisecond)
			g.chatPost(turn{id: "turn-2", sender: person, body: "ping", run: "run-2"})
			require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 20*time.Second, time.Millisecond)
			var given []string
			for _, task := range at.tasksGiven() {
				given = append(given, task.ID)
			}
			assert.Equal(t, []string{"turn-1", "turn-2"}, given)
			require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 2 }, 10*time.Second, time.Millisecond)
			_, replies := g.chatRecord()
			assert.Contains(t, []string{"", agentfake.HoldText}, replies["turn-1"], "only what it had said")
			connector.mu.Lock()
			defer connector.mu.Unlock()
			assert.Equal(t, secondRun, connector.runs[len(connector.runs)-1])
		})
	}
}
