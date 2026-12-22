package bot_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/bot"
)

func TestDriver_KeepsEachRecordedTasksResultAndRunsNoEndedOneAgain(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	// One message an earlier process ended without acknowledging, and one still to run.
	writeFile(t, filepath.Join(inbox, "001-ended"), "run me not")
	require.NoError(t, records.Create("001-ended", time.Now()))
	require.NoError(t, records.Finish("001-ended", agent.OutcomeCompleted, "ran before", time.Now()))
	writeFile(t, filepath.Join(inbox, "002-new"), "write the release notes")
	require.NoError(t, records.Create("002-new", time.Now()))

	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)

	require.Eventually(t, func() bool {
		entries, err := os.ReadDir(inbox)
		return err == nil && len(entries) == 0
	}, 5*time.Second, time.Millisecond)
	assert.Equal(t, 1, driver.Status().Completed, "the ended message is acknowledged without running")
	ended, err := records.Get("001-ended")
	require.NoError(t, err)
	assert.Equal(t, "ran before", ended.Result)
	ran, err := records.Get("002-new")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeCompleted, ran.Outcome)
	assert.Contains(t, ran.Result, "write the release notes", "the fake adapter's message events echo the input")
}

func TestDriver_KeepsASubagentsWordsOutOfItsTasksResult(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	writeFile(t, filepath.Join(inbox, "001-sub"), agentfake.SubagentText)
	require.NoError(t, records.Create("001-sub", time.Now()))
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)

	require.Eventually(t, func() bool {
		r, err := records.Get("001-sub")
		return err == nil && r.Outcome != ""
	}, 5*time.Second, time.Millisecond)
	ran, err := records.Get("001-sub")
	require.NoError(t, err)
	assert.NotContains(t, ran.Result, agentfake.SubagentSaid)
	// Control: the harness's own words are the result.
	assert.Contains(t, ran.Result, agentfake.SubagentText)
}

// answerer plays the daemon: once the record of id asks, it answers retry.
func answerer(t *testing.T, records *bot.MessageRecords, id, retry string) {
	t.Helper()
	go func() {
		for i := 0; i < 5000; i++ {
			if r, err := records.Get(id); err == nil && r.Retry == bot.RetryAsked {
				_ = records.Answer(id, retry, []string{"a"})
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
}

func TestDriver_RunsAFailedTaskAgainWhenTheDaemonSaysSoAndKeepsOneResult(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	writeFile(t, filepath.Join(inbox, "001-limit"), "write the release notes")
	require.NoError(t, records.Create("001-limit", time.Now()))
	answerer(t, records, "001-limit", bot.RetryRun)

	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	starts := &taskLog{}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, Tasks: starts, RetryWait: time.Minute, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	p.failFirst(1)
	runUntilCleanup(t, driver)

	require.Eventually(t, func() bool {
		r, err := records.Get("001-limit")
		return err == nil && r.Outcome != ""
	}, 5*time.Second, time.Millisecond)
	record, err := records.Get("001-limit")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeCompleted, record.Outcome, "the second run's end is the message's one result")
	assert.Empty(t, record.Retry)
	// The record is written before the driver tells the Tasks the end.
	told := []string{"started", "failed", "started", "done"}
	require.Eventually(t, func() bool { return slices.Equal(told, starts.seen()) },
		5*time.Second, time.Millisecond, "the Tasks were not told %v", told)
}

func TestDriver_EndsAFailedTaskTheDaemonWillNotRunAgain(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	writeFile(t, filepath.Join(inbox, "001-nope"), "write the release notes")
	require.NoError(t, records.Create("001-nope", time.Now()))
	answerer(t, records, "001-nope", bot.RetryNot)

	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	starts := &taskLog{}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, Tasks: starts, RetryWait: time.Minute, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	p.failFirst(1)
	runUntilCleanup(t, driver)

	require.Eventually(t, func() bool {
		r, err := records.Get("001-nope")
		return err == nil && r.Outcome != ""
	}, 5*time.Second, time.Millisecond)
	record, err := records.Get("001-nope")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeFailed, record.Outcome)
	assert.Equal(t, []string{"started", "failed"}, starts.seen(), "the failure is reported once")
}

// taskLog is a TaskReporter that notes what it was told.
type taskLog struct {
	mu   sync.Mutex
	list []string
}

func (l *taskLog) TaskStarted(string, string) { l.note("started") }
func (l *taskLog) TaskEnded(o bot.TaskOutcome, _ []bot.TaskLink) {
	l.note(string(o))
}
func (l *taskLog) Item(string, string, bot.TaskOutcome, []string) {}
func (l *taskLog) note(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.list = append(l.list, s)
}
func (l *taskLog) seen() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.list...)
}

// failFirst has the adapter's model answer 500 to its first n calls and 200 to each after, so the first
// n tasks given fail and the next completes.
func (p *adapterPlace) failFirst(n int32) {
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) <= n {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	p.t.Cleanup(model.Close)
	p.space.Model.BaseURL = model.URL
	p.mu.Lock()
	defer p.mu.Unlock()
	token := p.token
	p.adapter = agentfake.New(func() ([]byte, error) {
		p.mu.Lock()
		defer p.mu.Unlock()
		return []byte(p.token), nil
	}).WithModel(func(string) ([]byte, error) { return []byte(token), nil }, nil)
}

// runFailing runs one message "001-m" whose first n runs fail, with the daemon answering each ask from
// answers, and answers the tasks the reporter was told of and the record.
func runFailing(t *testing.T, text string, n int32, answers ...string) ([]string, bot.MessageRecord) {
	t.Helper()
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	writeFile(t, filepath.Join(inbox, "001-m"), text)
	require.NoError(t, records.Create("001-m", time.Now()))
	go func() {
		for _, answer := range answers {
			for i := 0; i < 5000; i++ {
				if r, err := records.Get("001-m"); err == nil && r.Retry == bot.RetryAsked {
					_ = records.Answer("001-m", answer, nil)
					break
				}
				time.Sleep(time.Millisecond)
			}
		}
	}()
	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	starts := &taskLog{}
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, Tasks: starts, RetryWait: time.Minute, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	p.failFirst(n)
	runUntilCleanup(t, driver)
	require.Eventually(t, func() bool {
		r, err := records.Get("001-m")
		return err == nil && r.Outcome != ""
	}, 5*time.Second, time.Millisecond)
	record, err := records.Get("001-m")
	require.NoError(t, err)
	// The record is written before the driver tells the Tasks the end.
	require.Eventually(t, func() bool {
		told := starts.seen()
		return len(told) > 0 && told[len(told)-1] != "started"
	}, 5*time.Second, time.Millisecond)
	return starts.seen(), record
}

func TestDriver_AMessageThatFailsOnEveryAccountEndsFailedWithOneResult(t *testing.T) {
	seen, record := runFailing(t, "write the release notes", 2, bot.RetryRun, bot.RetryNot)
	assert.Equal(t, []string{"started", "failed", "started", "failed"}, seen)
	assert.Equal(t, agent.OutcomeFailed, record.Outcome, "the last run's end is the message's one result")
	assert.Empty(t, record.Retry)
}

func TestDriver_ATaskThatUsedABuiltInToolIsNotAskedAboutAndNotRunAgain(t *testing.T) {
	seen, record := runFailing(t, agentfake.BuiltinToolText, 1, bot.RetryRun)
	assert.Equal(t, []string{"started", "failed"}, seen)
	assert.Equal(t, agent.OutcomeFailed, record.Outcome)
	assert.Empty(t, record.Tried)
}

func TestDriver_AMessageAskedAboutBeforeAHostRestartRunsFromItsFirstRunAndEndsOnce(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	records := bot.NewMessageRecords(t.TempDir())
	writeFile(t, filepath.Join(inbox, "001-m"), "write the release notes")
	require.NoError(t, records.Create("001-m", time.Now()))
	// The earlier host asked and was cut short before the daemon's answer was read.
	require.NoError(t, records.Ask("001-m", "limit"))
	require.NoError(t, records.Answer("001-m", bot.RetryRun, []string{"a"}))

	waits := &sleeps{}
	logger := slog.New(slog.NewTextHandler(&logs{}, nil))
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
		Records: records, RetryWait: time.Minute, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
	require.Eventually(t, func() bool {
		r, err := records.Get("001-m")
		return err == nil && r.Outcome != ""
	}, 5*time.Second, time.Millisecond)
	record, err := records.Get("001-m")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeCompleted, record.Outcome)
	assert.Empty(t, record.Retry)
	assert.Empty(t, record.Said)
}

func TestDriver_LogsWhyATaskFailedAndNothingOfOneThatCompleted(t *testing.T) {
	p := startAdapter(t)
	inbox := t.TempDir()
	writeFile(t, filepath.Join(inbox, "001-fails"), "write the release notes")
	writeFile(t, filepath.Join(inbox, "002-works"), "and the patch notes")
	out := &logs{}
	waits := &sleeps{}
	p.failFirst(1)
	driver := runDriver(t, p, driverBot(agentfake.Harness), inbox, waits, out)

	require.Eventually(t, func() bool { return driver.Status().Completed == 1 && driver.Status().Failed == 1 }, 5*time.Second, time.Millisecond)
	var failed []string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.Contains(line, "task failed") {
			failed = append(failed, line)
		}
	}
	require.Len(t, failed, 1, "the one task that failed is logged once, the one that completed not at all")
	assert.Contains(t, failed[0], "task=001-fails")
	assert.Contains(t, failed[0], `reason="the model answered 500"`)
}
