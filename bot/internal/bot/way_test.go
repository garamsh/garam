package bot_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

const hub = "garam"

// startWays runs a Workspace of a place that serves hub by a run's way and tool as any, until its
// session is ready.
func startWays(t *testing.T, c *trustingConnector) *bot.Workspace {
	t.Helper()
	c.tools = []access.Tool{{Name: tool, URL: "https://tools.example/" + tool}, {Name: hub, URL: "https://tools.example/" + hub, Way: true}}
	w, _ := startTrusting(t, c)
	require.Eventually(t, func() bool { _, ready := w.Session(); return ready }, 10*time.Second, 5*time.Millisecond)
	return w
}

func TestWorkspace_GivesEachRunAWayOfItsOwnThatEndsWithIt(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	files := writtenFiles(c)
	require.Contains(t, files, bot.ToolTokenPath(tool), "control: a tool of no way has its token before a run")
	assert.NotContains(t, files, bot.ToolTokenPath(hub), "a tool of a way has one before a run")

	require.NoError(t, w.BeginRun(t.Context(), "one", "", true))
	first := writtenFiles(c)[bot.ToolTokenPath(hub)]
	assert.Contains(t, w.Secrets(), first)
	require.NoError(t, w.BeginRun(t.Context(), "one", "", true), "a run begun again keeps its way")
	w.EndRun(t.Context())
	require.NoError(t, w.BeginRun(t.Context(), "two", "", true))
	second := writtenFiles(c)[bot.ToolTokenPath(hub)]

	one, two := strings.TrimPrefix(first, "of "), strings.TrimPrefix(second, "of ")
	assert.NotEqual(t, one, two)
	assert.NoError(t, access.CheckWay(one))
	// The ways a process before this one opened are ended before its first.
	assert.Equal(t, []string{"DELETE", "PUT " + one, "DELETE " + one, "PUT " + two}, c.asked())
}

func TestWorkspace_BeginsNoRunWhileTheWayBeforeIsNotEnded(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	require.NoError(t, w.BeginRun(t.Context(), "one", "", true))
	one := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
	c.mu.Lock()
	c.ways, c.refuseWays = nil, 1<<20
	c.mu.Unlock()

	w.EndRun(t.Context())
	// Its end is asked again with no run to ask for it.
	require.Eventually(t, func() bool { return len(c.asked()) > 3 }, 10*time.Second, 5*time.Millisecond)
	require.Error(t, w.BeginRun(t.Context(), "two", "", true))
	require.Error(t, w.BeginRun(t.Context(), "two", "", true), "asked again, it begins on the way before")
	for _, call := range c.asked() {
		assert.Equal(t, "DELETE "+one, call)
	}

	c.mu.Lock()
	c.refuseWays = 0
	c.mu.Unlock()
	require.NoError(t, w.BeginRun(t.Context(), "two", "", true))
	assert.NotEqual(t, "of "+one, writtenFiles(c)[bot.ToolTokenPath(hub)])
}

func TestWorkspace_WritesARunsTokensAnewWhileItGoesOnAndNoLonger(t *testing.T) {
	c := &trustingConnector{life: 1}
	w := startWays(t, c)
	require.NoError(t, w.BeginRun(t.Context(), "one", "", true))
	one := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
	require.Eventually(t, func() bool {
		renewed := 0
		for _, call := range c.asked() {
			if call == "PUT "+one {
				renewed++
			}
		}
		return renewed > 1
	}, 10*time.Second, 5*time.Millisecond)

	w.EndRun(t.Context())
	asked := len(c.asked())
	time.Sleep(time.Second)
	assert.Len(t, c.asked(), asked, "the tokens of an ended way are asked for")
}

func TestWorkspace_OpensItsWayAgainSoonOnceTheConnectorAnswersAfterABreak(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	w.Redialled()
	require.NoError(t, w.BeginRun(t.Context(), "one", "run-1", true))
	one := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, []string{"DELETE", "PUT " + one}, c.asked(), "control: its tokens stand an hour")
	// The break before the way was opened is none of its own, so no renewal of it is due soon.
	for _, d := range c.slept.recorded() {
		require.False(t, d > time.Millisecond && d <= 5*time.Second, "a renewal due in %s", d)
	}
	before := len(c.slept.recorded())

	w.Redialled()

	again := func() bool { return slices.Equal(c.asked(), []string{"DELETE", "PUT " + one, "PUT " + one}) }
	require.Eventually(t, again, 10*time.Second, time.Millisecond, "%v", c.asked())
	c.mu.Lock()
	assert.Equal(t, []string{`{"run":"run-1"}`, `{"run":"run-1"}`}, c.runs, "a connector that started again is told the run")
	c.mu.Unlock()
	soon := slices.DeleteFunc(c.slept.recorded()[before:], func(d time.Duration) bool { return d > time.Minute })
	require.NotEmpty(t, soon, "every Bot of the connector asks at once")
	assert.LessOrEqual(t, slices.Max(soon), 5*time.Second)
}

// noHub has the place serve hub no more.
func noHub(c *trustingConnector) {
	c.setTools([]access.Tool{{Name: tool, URL: "https://tools.example/" + tool}})
}

func TestWorkspace_EndsTheWayBeforeWhereThePlaceServesItsToolNoMore(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	require.NoError(t, w.BeginRun(t.Context(), "one", "", true))
	one := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
	noHub(c)
	w.Rewrite()
	require.Eventually(t, func() bool { space, _ := w.Session(); return len(space.Tools) == 1 }, 10*time.Second, time.Millisecond)

	require.NoError(t, w.BeginRun(t.Context(), "two", "", true))

	assert.Equal(t, []string{"DELETE", "PUT " + one, "DELETE " + one}, c.asked())
}

func TestWorkspace_WaitsWhereThePlaceServesAWaysToolNoMoreInARun(t *testing.T) {
	c := &trustingConnector{life: 1}
	w := startWays(t, c)
	require.NoError(t, w.BeginRun(t.Context(), "one", "", true))
	one := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
	noHub(c)
	w.Rewrite()
	ended := func() bool { return slices.Contains(c.asked(), "DELETE "+one) }
	require.Eventually(t, ended, 10*time.Second, time.Millisecond)

	// Its tool is back within the run, which has a way anew.
	c.setTools([]access.Tool{{Name: hub, URL: "https://tools.example/" + hub, Way: true}})
	w.Rewrite()

	require.Eventually(t, func() bool {
		now := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
		return now != one
	}, 10*time.Second, time.Millisecond)
}

// The end of a run answers a person, so no call beside it holds it back.
func TestWorkspace_EndsARunWhileItsSessionsTokensAreWaitedFor(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	require.NoError(t, w.BeginRun(t.Context(), "one", "", true))
	one := strings.TrimPrefix(writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
	release := c.waits()
	t.Cleanup(release)
	w.Rewrite()
	<-c.holding

	w.EndRun(t.Context())

	assert.Contains(t, c.asked(), "DELETE "+one)
}

// A run given by a process before this one may have a way that this one knows no name of.
func TestWorkspace_EndsEveryWayAtTheEndOfARunItDidNotBegin(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)
	c.mu.Lock()
	c.refuseWays = 1
	c.mu.Unlock()

	w.EndRun(t.Context())

	require.Eventually(t, func() bool { return len(c.asked()) == 2 }, 10*time.Second, time.Millisecond, "an end refused is not asked again")
	w.EndRun(t.Context())
	assert.Equal(t, []string{"DELETE", "DELETE"}, c.asked(), "ended once, there is none of before")
}

// An adapter that does not say when a run's processes have ended has the tokens of no way, as before.
func TestWorkspace_HasTokensOfNoWayForAnAdapterThatHoldsNoRunBack(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)

	require.NoError(t, w.BeginRun(t.Context(), "one", "", false))

	assert.Equal(t, "tool-token", writtenFiles(c)[bot.ToolTokenPath(hub)])
	assert.Empty(t, c.asked())
	require.NoError(t, w.BeginRun(t.Context(), "two", "", true), "the adapter is a newer one now")
	assert.Contains(t, writtenFiles(c)[bot.ToolTokenPath(hub)], "of ")
}

// serveByWay adds a tool reached by a run's way.
func (p *adapterPlace) serveByWay() {
	p.space.Tools = append(p.space.Tools, access.Tool{Name: hub, URL: "https://tools.place.test/" + hub, Way: true})
}

func TestDriver_BeginsEachRunBeforeItsTaskAndEndsItAfter(t *testing.T) {
	p := startAdapter(t)
	p.serveByWay()
	p.refuseRuns = 1
	inbox := t.TempDir()
	for _, name := range []string{"a", "b"} {
		require.NoError(t, os.WriteFile(filepath.Join(inbox, name+".txt"), []byte("hello"), 0o600))
	}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 20*time.Second, 5*time.Millisecond)

	given := p.tasksGiven()
	require.Len(t, given, 2, "a task was given while its run could not begin")
	assert.Equal(t, []string{"begin " + given[0].ID + " true", "end", "begin " + given[1].ID + " true", "end"}, p.ran())
}

// The place may serve no tool of a way yet, and one it serves later must meet no process of a run before.
func TestDriver_BeginsNoRunWhileAnotherRunsProcessIsLeft(t *testing.T) {
	p := startAdapter(t)
	p.ending.Store(true)
	inbox := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(inbox, "a.txt"), []byte("hello"), 0o600))
	waits := &sleeps{}
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, &logs{})
	require.Eventually(t, func() bool { return p.sawEnding.Load() > 2 }, 20*time.Second, 5*time.Millisecond)
	assert.Empty(t, p.ran())
	assert.Empty(t, p.tasksGiven())
	require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonRunEnding }, 20*time.Second, 5*time.Millisecond)

	p.ending.Store(false)
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 20*time.Second, 5*time.Millisecond)
	assert.Len(t, p.ran(), 2)
	assert.Empty(t, driver.Status().Reason)
}

// Where the system shows the adapter no processes, `idle` says nothing of them.
func TestDriver_GivesNoRunAWayWhereTheAdapterCannotTellWhatIsLeft(t *testing.T) {
	p := startAdapter(t)
	p.serveByWay()
	p.blind.Store(true)
	release := agent.SpecRelease
	p.release.Store(&release)
	inbox := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(inbox, "a.txt"), []byte("hello"), 0o600))
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 20*time.Second, 5*time.Millisecond)

	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, []string{"begin " + given[0].ID + " false", "end"}, p.ran())
}

// An adapter before interface 2's 0.21.0 does not say when nothing of a run is left, so its runs have
// no way of their own.
func TestDriver_SaysThatAnEarlierAdapterEndsNoRun(t *testing.T) {
	p := startAdapter(t)
	p.serveByWay()
	earlier := "0.20.0"
	p.release.Store(&earlier)
	inbox := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(inbox, "a.txt"), []byte("hello"), 0o600))
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, &sleeps{}, &logs{})
	require.Eventually(t, func() bool { return driver.Status().Completed == 1 }, 20*time.Second, 5*time.Millisecond)

	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, []string{"begin " + given[0].ID + " false", "end"}, p.ran())
}

// A run that goes on past the process that gave it is begun again by the next, whose place knows no way
// of it.
func TestDriver_BeginsARunItFindsGoingOn(t *testing.T) {
	h := newHandover(t, "m1")
	h.start(driverBot(agentfake.Harness), nil)
	h.eventually(func() bool { return len(h.adapter.ran()) == 1 }, "the task is given")
	run := h.adapter.ran()[0]
	require.Len(t, h.place.ran(), 1)

	h.start(driverBot(agentfake.Harness), nil)

	h.eventually(func() bool { return len(h.place.ran()) == 2 }, "the run is begun again")
	assert.Contains(t, h.place.ran()[1], "begin "+run+" ")
	assert.Len(t, h.adapter.ran(), 1, "control: the task is not given anew")
	h.adapter.end(agent.OutcomeCompleted)
	h.eventually(h.done("m1"), "the task ends")
	assert.Equal(t, "end", h.place.ran()[2])
}

func TestWorkspace_OpensAWayForTheRunGaramNamed(t *testing.T) {
	c := &trustingConnector{}
	w := startWays(t, c)

	require.NoError(t, w.BeginRun(t.Context(), "one", "run-1", true))
	first := writtenFiles(c)[bot.ToolTokenPath(hub)]
	require.NoError(t, w.BeginRun(t.Context(), "one", "run-2", true))
	assert.NotEqual(t, first, writtenFiles(c)[bot.ToolTokenPath(hub)], "a task handed out again as another run has another way")
	w.EndRun(t.Context())
	require.NoError(t, w.BeginRun(t.Context(), "two", "", true))

	c.mu.Lock()
	defer c.mu.Unlock()
	assert.Equal(t, []string{`{"run":"run-1"}`, `{"run":"run-2"}`, ""}, c.runs)
}

func TestDriver_BeginsATurnAsTheRunGaramMadeForIt(t *testing.T) {
	g := startGaram(t)
	out := &logs{}
	p := startAdapter(t)
	p.serveByWay()
	driver := runDriverOn(t, p, driverBot(agentfake.Harness), chatBot(t, g, out), &sleeps{}, out)

	g.chatPost(turn{id: "turn-1", sender: person, body: "ping", run: "run-1"}, turn{id: "turn-2", sender: person, body: "again"})
	require.Eventually(t, func() bool { return driver.Status().Completed == 2 }, 10*time.Second, time.Millisecond)

	assert.Equal(t, []string{"begin turn-1 true run-1", "end", "begin turn-2 true", "end"}, p.ran())
}
