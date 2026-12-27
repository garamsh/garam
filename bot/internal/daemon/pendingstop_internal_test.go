package daemon

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// stopped is a place of the Bot "ada" that is stopped over and started again.
type stopped struct {
	*testing.T
	opts Options
	now  time.Time
	*service
}

func newStopped(t *testing.T) *stopped {
	t.Helper()
	p := &stopped{T: t, now: time.Now()}
	p.opts = Options{StateDir: filepath.Join(t.TempDir(), "state"), Now: func() time.Time { return p.now }}
	p.start("child-1")
	putBotWithEgressHosts(t, p.service)

	return p
}

func (p *stopped) start(instance string) {
	p.Helper()
	svc, err := NewService(p.opts)
	require.NoError(p, err)
	p.service = svc.(*service)
	p.SetHost(v1alpha1.HostRunning, instance, "")
}

// restarts ends the daemon as it is stopped, and starts the next, whose host is instance.
func (p *stopped) restarts(instance string) {
	p.Helper()
	p.SetHost(v1alpha1.HostStopped, "", "")
	p.now = p.now.Add(time.Second)
	p.start(instance)
}

// takes gives the Bot the message, and begins has the host instance report its task.
func (p *stopped) takes(message string) {
	p.Helper()
	_, err := p.GiveMessage("ada", message, v1alpha1.NewMessage{Content: "hello"})
	require.NoError(p, err)
}

func (p *stopped) begins(instance, message string) {
	p.Helper()
	_, err := p.MessageEnvironment("ada", message)
	require.NoError(p, err)
	require.NoError(p, p.ReportTask(instance, "ada", "t-"+instance+message, hosting.Task{Summary: "hello", Message: message}))
}

// takeOut removes the message from the inbox, as the host does once its task is done.
func (p *stopped) takeOut(message string) {
	p.Helper()
	require.NoError(p, os.Remove(filepath.Join(InboxDir(p.opts.StateDir), "ada", message)))
}

func (p *stopped) records() *bot.MessageRecords {
	return bot.NewMessageRecords(filepath.Join(MessagesDir(p.opts.StateDir), "ada"))
}

func (p *stopped) ticks() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.completeStopsLocked()
}

// stopping asserts that the stop waits for the task of the message, or is complete where message is empty.
func (p *stopped) stopping(message string) {
	p.Helper()
	e, err := p.Object(v1alpha1.KindBot, "ada")
	require.NoError(p, err)
	assert.Equal(p, message != "", e.Stopping, "stopping")
	assert.Equal(p, message == "", e.Stopped, "stopped")
	assigned, _ := p.Assignment()
	if message == "" {
		assert.Empty(p, assigned.Bots)
		return
	}
	require.Len(p, assigned.Bots, 1)
	assert.True(p, assigned.Bots[0].Drain)
	assert.Equal(p, message, assigned.Bots[0].Resume)
}

func (p *stopped) stopsAfter() {
	p.Helper()
	_, err := p.StopAfterCurrent("ada")
	require.NoError(p, err)
}

// pending is a place started again while the Bot's stop waited for the task of "first".
func pending(t *testing.T) *stopped {
	t.Helper()
	p := newStopped(t)
	p.takes("first")
	p.begins("child-1", "first")
	p.stopsAfter()
	p.stopping("first")
	p.restarts("child-2")
	p.stopping("first")

	return p
}

func TestPendingStop_OfARestartWaitsForTheTaskTakenUpAgain(t *testing.T) {
	p := pending(t)
	p.now = p.now.Add(2 * awaitedMost)
	p.ticks()
	p.stopping("first")
	p.begins("child-2", "first")
	p.ticks()
	p.stopping("first")
	p.restarts("child-3")
	p.stopping("first")

	p.begins("child-3", "first")
	require.NoError(t, p.records().Finish("first", agent.OutcomeCompleted, "", p.now))
	require.NoError(t, p.ReportTask("child-3", "ada", "t-child-3first", hosting.Task{Summary: "hello", Message: "first", Outcome: v1alpha1.OutcomeDone}))
	p.stopping("")
	p.restarts("child-4")
	p.stopping("")
}

func TestPendingStop_OfARestartCompletesWhereItsTaskComesNoMore(t *testing.T) {
	for name, c := range map[string]func(*stopped){
		"its record has the end": func(p *stopped) {
			require.NoError(p, p.records().Finish("first", agent.OutcomeCompleted, "", p.now))
			p.ticks()
		},
		"the message is no longer in the inbox": func(p *stopped) {
			p.takeOut("first")
			p.ticks()
		},
		"its record is broken": func(p *stopped) {
			require.NoError(p, os.WriteFile(filepath.Join(MessagesDir(p.opts.StateDir), "ada", "first.json"), []byte("{"), 0o600))
			p.ticks()
			m, err := p.Message("ada", "first")
			require.NoError(p, err)
			assert.Equal(p, v1alpha1.OutcomeFailed, m.Outcome, "its client sees its end")
		},
		"the message is forgotten": func(p *stopped) {
			_, err := p.EndForgottenMessages("ada", []string{"first"})
			require.NoError(p, err)
		},
		"the host that took it up fails": func(p *stopped) {
			p.begins("child-2", "first")
			p.HostTerminated("Failed", "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := pending(t)
			c(p)
			p.stopping("")
			var state kept
			raw, err := os.ReadFile(filepath.Join(p.opts.StateDir, stateFile))
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(raw, &state))
			assert.Equal(t, []string{"ada"}, state.Stopped)
			assert.Empty(t, state.Stopping, "that it is complete is kept")
		})
	}
	t.Run("it ended while no daemon ran", func(t *testing.T) {
		p := pending(t)
		require.NoError(t, p.records().Finish("first", agent.OutcomeCompleted, "", p.now))
		p.restarts("child-3")
		p.stopping("")
	})
	t.Run("the host fails before it takes it up", func(t *testing.T) {
		p := pending(t)
		p.HostTerminated("Failed", "")
		p.stopping("first")
	})
}

func TestPendingStop_ForAMessageOfAControllerIsWaitedForSomeTime(t *testing.T) {
	p := newStopped(t)
	require.NoError(t, p.ReportTask("child-1", "ada", "t-1", hosting.Task{Summary: "hello", Message: "theirs"}))
	p.stopsAfter()
	p.restarts("child-2")
	p.now = p.now.Add(awaitedMost - time.Second)
	p.ticks()
	p.stopping("theirs")
	p.now = p.now.Add(time.Second)
	p.ticks()
	p.stopping("")
}

func TestPendingStop_WaitsForTheTaskTheHostTookAsTheStopCame(t *testing.T) {
	p := newStopped(t)
	p.takes("first")
	p.takes("second")
	p.begins("child-1", "first")
	p.stopsAfter()
	p.begins("child-1", "second")
	p.stopping("second")
	p.restarts("child-2")
	p.stopping("second")
}

func TestPendingStop_StartsAgainWhereTheBotIsStarted(t *testing.T) {
	p := pending(t)
	_, err := p.SetStopped("ada", false)
	require.NoError(t, err)
	p.restarts("child-3")
	e, err := p.Object(v1alpha1.KindBot, "ada")
	require.NoError(t, err)
	assert.False(t, e.Stopping || e.Stopped)
	assigned, _ := p.Assignment()
	require.Len(t, assigned.Bots, 1)
	assert.False(t, assigned.Bots[0].Drain)
	assert.Empty(t, assigned.Bots[0].Resume)
}

func TestStopAfterCurrent_WaitsForATaskThatTheHostOfARestartHasNotTakenUpYet(t *testing.T) {
	for name, c := range map[string]struct {
		before func(*stopped)
		want   string
	}{
		"its task began": {before: func(p *stopped) { p.begins("child-1", "first") }, want: "first"},
		"it only waits":  {before: func(*stopped) {}},
	} {
		t.Run(name, func(t *testing.T) {
			p := newStopped(t)
			p.takes("first")
			c.before(p)
			p.restarts("child-2")
			p.stopsAfter()
			p.stopping(c.want)
		})
	}
	t.Run("long after the start", func(t *testing.T) {
		p := newStopped(t)
		p.takes("first")
		p.begins("child-1", "first")
		p.restarts("child-2")
		p.now = p.now.Add(awaitedMost)
		p.stopsAfter()
		p.stopping("")
	})
}

func TestAccessServer_KeepsTheEndThatAWorkspaceOfBeforeKept(t *testing.T) {
	end := []agent.Event{{Seq: 1, Task: "first", Type: agent.EventMessage, Text: "said"}, {Seq: 2, Task: "first", Type: agent.EventTaskDone, Outcome: agent.OutcomeCompleted}}
	of := func(l *lasting) []agent.Event {
		events, err := bot.NewMessageRecords(filepath.Join(MessagesDir(l.svc.(*service).opts.StateDir), "ada")).EndOf("first")
		require.NoError(l, err)
		return events
	}
	for name, c := range map[string]struct {
		before func(*lasting)
		want   []agent.Event
	}{
		"its message waits for it":    {before: func(*lasting) {}, want: end},
		"its message has its end":     {before: func(l *lasting) { l.ends("first") }},
		"it cannot be read":           {before: func(l *lasting) { l.provider.unreadable = os.ErrInvalid }},
		"it is another run's than it": {before: func(l *lasting) { l.provider.taskEnd = []agent.Event{{Seq: 1, Task: "theirs"}} }},
	} {
		t.Run(name, func(t *testing.T) {
			l := newLasting(t, "example.com")
			require.NoError(t, l.begins("first"))
			l.provider.taskEnd = end
			c.before(l)
			require.Equal(t, http.StatusOK, l.acquire())
			assert.ElementsMatch(t, c.want, of(l))
			assert.Empty(t, l.provider.taskEnd, "it is kept once")
			assert.NoError(t, l.provider.unreadable)
		})
	}
	t.Run("it cannot be kept", func(t *testing.T) {
		l := newLasting(t, "example.com")
		require.NoError(t, l.begins("first"))
		l.provider.taskEnd = end
		dir := filepath.Join(MessagesDir(l.svc.(*service).opts.StateDir), "ada")
		require.NoError(t, os.Mkdir(filepath.Join(dir, ".end"), 0o700))
		require.NotEqual(t, http.StatusOK, l.acquire())
		assert.Equal(t, end, l.provider.taskEnd)
		require.NoError(t, os.Remove(filepath.Join(dir, ".end")))
		require.Equal(t, http.StatusOK, l.acquire())
		assert.Equal(t, end, of(l))
	})
}
