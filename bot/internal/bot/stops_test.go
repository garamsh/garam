package bot_test

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// runStopping runs a driver at p on source with the stops of a place.
func runStopping(t *testing.T, p *adapterPlace, source bot.MessageSource, tasks bot.TaskReporter, stops *bot.Stops) {
	t.Helper()
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: source, Tasks: tasks, Stops: stops, Sleep: (&sleeps{}).sleep,
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
}

func TestDriver_NeverBeginsAStoppedMessage(t *testing.T) {
	p := startAdapter(t)
	mailbox, told, stops := newFakeMailbox(), &taskReports{}, &bot.Stops{}
	stops.Set([]string{"1"})
	runStopping(t, p, mailbox, told, stops)
	mailbox.order("1", "do not")
	mailbox.order("2", "do")

	require.Eventually(t, func() bool { return len(told.all()) == 4 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, []string{"started Message", "ended cancelled", "started Message", "ended done"}, told.all())
	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, "2", given[0].ID)
}

func TestDriver_StopsTheTaskOfAMessageStoppedWhileItRuns(t *testing.T) {
	p := startAdapter(t)
	mailbox, told, stops := newFakeMailbox(), &taskReports{}, &bot.Stops{}
	runStopping(t, p, mailbox, told, stops)
	mailbox.order("1", agentfake.HoldText)
	require.Eventually(t, taskRunning(p, "1"), 5*time.Second, time.Millisecond)

	stops.Set([]string{"1"})

	// Well within the time a read of events is held.
	require.Eventually(t, func() bool { return len(told.all()) == 2 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, []string{"started Message", "ended cancelled"}, told.all())
}

func TestDriver_SaysNothingForTheBotWhereAStoppedTurnSaidNothing(t *testing.T) {
	g := startGaram(t, time.Now)
	out := &logs{}
	source := chatBot(t, g, out)
	p := startAdapter(t)
	stops := &bot.Stops{}
	stops.Set([]string{"turn-1"})
	runStopping(t, p, source, &taskReports{}, stops)

	g.chatPost(turn{id: "turn-1", sender: person, body: "ping"}, turn{id: "turn-2", sender: person, body: "and again"})
	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 2 }, 10*time.Second, time.Millisecond)

	_, replies := g.chatRecord()
	assert.Equal(t, map[string]string{"turn-2": "and again"}, replies)
}

func TestDriver_AMessageStoppedWhileItsRetryIsAwaitedEndsStopped(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	writeFile(t, filepath.Join(inbox, "001-m"), "write the release notes")
	require.NoError(t, records.Create("001-m", time.Now()))
	waits, stops, told := &sleeps{}, &bot.Stops{}, &taskLog{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, Tasks: told, Stops: stops, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	p.failFirst(1)
	runUntilCleanup(t, driver)
	require.Eventually(t, func() bool {
		r, err := records.Get("001-m")
		return err == nil && r.Retry == bot.RetryAsked
	}, 5*time.Second, time.Millisecond)

	stops.Set([]string{"001-m"})

	require.Eventually(t, func() bool {
		r, err := records.Get("001-m")
		return err == nil && r.Outcome != ""
	}, 5*time.Second, time.Millisecond)
	record, err := records.Get("001-m")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeStopped, record.Outcome)
}

// A driver that comes after the one that gave a task reads that task's environment before it reports the
// steps the task already took.
func TestDriver_ReportsTheStepsOfATaskGivenBeforeIt(t *testing.T) {
	p := startAdapter(t)
	// The fake harness calls its tool only where it calls a model.
	p.failFirst(0)
	mailbox := newFakeMailbox()
	first, err := bot.NewDriver(bot.DriverConfig{Bot: driverBot(agentfake.Harness), Place: p, Messages: mailbox, Sleep: (&sleeps{}).sleep})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		first.Run(ctx)
	}()
	mailbox.order("0", "hello")
	require.Eventually(t, func() bool { return first.Status().Completed == 1 }, 5*time.Second, time.Millisecond)
	cancel()
	<-done
	status, body := p.call(http.MethodPost, "sessions/bot/tasks", agent.TaskRequest{ID: "1", Input: []agent.Input{{Text: agentfake.BuiltinToolText}}})
	require.Less(t, status, 300, string(body))

	told := &steppedLog{}
	second := newFakeMailbox()
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: second, Tasks: told,
		Environments: &environments{}, Sleep: (&sleeps{}).sleep,
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	second.order("1", agentfake.BuiltinToolText)

	require.Eventually(t, func() bool { return told.stepped.Load() > 0 }, 5*time.Second, time.Millisecond)
}

// steppedLog counts the steps reported.
type steppedLog struct {
	taskLog
	stepped atomic.Int32
}

func (l *steppedLog) Step(daemon.StepContent) { l.stepped.Add(1) }
