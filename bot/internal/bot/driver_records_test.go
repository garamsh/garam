package bot_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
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
		Records: records, Tasks: starts, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep, Logger: logger,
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
		Records: records, Tasks: starts, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	p.failFirst(1)
	runUntilCleanup(t, driver)

	awaitFinished(t, driver, starts)
	record, err := records.Get("001-nope")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeFailed, record.Outcome)
	assert.Equal(t, []string{"started", "failed", "settled"}, starts.seen(), "the failure is reported once")
}

// awaitFinished waits until driver has finished a task and told starts its end. An end the Tasks have had
// is told again before the driver's status names the task, and one they have not had only after.
func awaitFinished(t *testing.T, driver *bot.Driver, starts *taskLog) {
	t.Helper()
	require.Eventually(t, func() bool {
		told := starts.seen()
		return driver.Status().LastTask != nil && len(told) > 0 && told[len(told)-1] != "started"
	}, 5*time.Second, time.Millisecond)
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
func (l *taskLog) TaskSettled()                                   { l.note("settled") }
func (l *taskLog) Item(string, string, bot.TaskOutcome, []string) {}
func (l *taskLog) Step(daemon.StepContent)                        {}
func (l *taskLog) Output(daemon.StepContent)                      {}
func (l *taskLog) Heard()                                         {}
func (l *taskLog) Usage(agent.Usage)                              {}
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
	return runFailingOn(t, bot.NewMessageRecords(t.TempDir()), text, n, answers...)
}

// runFailingOn is runFailing with the message kept in records.
func runFailingOn(t *testing.T, records *bot.MessageRecords, text string, n int32, answers ...string) ([]string, bot.MessageRecord) {
	t.Helper()
	p := startAdapter(t)
	inbox := t.TempDir()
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
		Records: records, Tasks: starts, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep, Logger: logger,
	})
	require.NoError(t, err)
	p.failFirst(n)
	runUntilCleanup(t, driver)
	awaitFinished(t, driver, starts)
	record, err := records.Get("001-m")
	require.NoError(t, err)
	return starts.seen(), record
}

func TestDriver_AMessageThatFailsOnEveryAccountEndsFailedWithOneResult(t *testing.T) {
	seen, record := runFailing(t, "write the release notes", 2, bot.RetryRun, bot.RetryNot)
	assert.Equal(t, []string{"started", "failed", "started", "failed", "settled"}, seen)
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

// restsUntil is a source that gives a message's environment only while the Bot's accounts do not rest.
type restsUntil struct {
	rests   atomic.Bool
	refused atomic.Int32
}

func (r *restsUntil) Environment(context.Context, string) (map[string]string, error) {
	if r.rests.Load() {
		r.refused.Add(1)
		return nil, errors.New("every account rests")
	}

	return map[string]string{}, nil
}

func TestDriver_AMessageHeldAtALimitRunsOnceAfterAHostRestart(t *testing.T) {
	inbox, dir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(inbox, "001-m"), "write the release notes")
	require.NoError(t, bot.NewMessageRecords(dir).Create("001-m", time.Now()))
	source := &restsUntil{}
	// host runs one host over the message until its end is called, with a workspace of its own.
	host := func(fails int32) (*bot.MessageRecords, *taskLog, func()) {
		p, records, seen, waits := startAdapter(t), bot.NewMessageRecords(dir), &taskLog{}, &sleeps{}
		logger := slog.New(slog.NewTextHandler(&logs{}, nil))
		driver, err := bot.NewDriver(bot.DriverConfig{
			Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
			Records: records, Tasks: seen, Environments: source, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep, Logger: logger,
		})
		require.NoError(t, err)
		p.failFirst(fails)
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); driver.Run(ctx) }()

		return records, seen, func() { cancel(); <-done }
	}
	held := func() {
		t.Helper()
		before := source.refused.Load()
		require.Eventually(t, func() bool { return source.refused.Load() > before }, 5*time.Second, time.Millisecond)
	}

	records, first, end := host(1)
	require.Eventually(t, func() bool { r, err := records.Get("001-m"); return err == nil && r.Retry == bot.RetryAsked }, 5*time.Second, time.Millisecond)
	source.rests.Store(true)
	require.NoError(t, records.Answer("001-m", bot.RetryRun, []string{"a"}))
	held()
	assert.Equal(t, []string{"started", "failed", "started"}, first.seen())
	end()

	records, second, end := host(0)
	defer end()
	held()
	r, err := records.Get("001-m")
	require.NoError(t, err)
	assert.Empty(t, r.Outcome, "it waits, and is not failed")
	source.rests.Store(false)
	require.Eventually(t, func() bool { return slices.Contains(second.seen(), "done") }, 5*time.Second, time.Millisecond)
	// Another pass over the inbox takes nothing of it again.
	time.Sleep(100 * time.Millisecond)
	assert.Equal(t, []string{"started", "done"}, second.seen())
	r, err = records.Get("001-m")
	require.NoError(t, err)
	assert.Equal(t, agent.OutcomeCompleted, r.Outcome)
	assert.Equal(t, []string{"a"}, r.Tried)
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

// A run its engine's login cut short is given again where it did nothing, and ends where it had called a
// tool. A workspace that restarted for another reason runs its task again as before.
func TestDriver_ARunThatLostItsLoginRunsAgainOnlyWhereItCalledNoTool(t *testing.T) {
	for name, c := range map[string]struct {
		acted    string
		signIn   bool
		runAgain bool
	}{
		"it called no tool":                 {signIn: true, runAgain: true},
		"an earlier message called one":     {acted: "000", signIn: true, runAgain: true},
		"it called a tool":                  {acted: "001", signIn: true},
		"it called one, for another reason": {acted: "001", runAgain: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			inbox := t.TempDir()
			records := bot.NewMessageRecords(t.TempDir())
			writeFile(t, filepath.Join(inbox, "001"), agentfake.HoldText)
			require.NoError(t, records.Create("001", time.Now()))
			waits := &sleeps{}
			logger := slog.New(slog.NewTextHandler(&logs{}, nil))
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, logger),
				Records: records, RetryWait: time.Minute, LoginFolders: true, Sleep: waits.sleep, Logger: logger,
			})
			require.NoError(t, err)
			runUntilCleanup(t, driver)
			working := func() bool { s, ok := p.session(); return ok && s.State == agent.SessionWorking }
			require.Eventually(t, working, 5*time.Second, time.Millisecond)
			require.Eventually(t, func() bool {
				from, events := p.readFrom(), p.events()
				said := slices.ContainsFunc(events, func(e agent.Event) bool { return e.Type == agent.EventMessage })
				return said && len(from) > 0 && from[len(from)-1] == strconv.Itoa(len(events))
			}, 5*time.Second, time.Millisecond, "what it says is read")
			if c.acted != "" {
				require.NoError(t, records.Acted(c.acted))
			}
			if c.signIn {
				require.NoError(t, records.LoginStops())
			}

			p.restart("restarted-adapter-token-0123456789abcdef")
			if c.runAgain {
				require.Eventually(t, working, 5*time.Second, time.Millisecond)
				record, err := records.Get("001")
				require.NoError(t, err)
				assert.Empty(t, record.Outcome)
			} else {
				require.Eventually(t, func() bool { return driver.Status().Failed == 1 }, 5*time.Second, time.Millisecond)
				record, err := records.Get("001")
				require.NoError(t, err)
				assert.Equal(t, agent.OutcomeFailed, record.Outcome)
				assert.True(t, record.LoginEnded)
				assert.Contains(t, record.Result, agentfake.HoldText, "what it had said is kept")
				assert.False(t, working())
			}
			require.Eventually(t, func() bool {
				stopped, _, err := records.CutShort("001")
				return err == nil && !stopped
			}, 5*time.Second, time.Millisecond, "the stop is dealt with once")
		})
	}
}

// The daemon says that it stops the workspace, the engine ends with it and the adapter reports the task
// failed, and only then is the adapter gone.
func TestDriver_ATaskThatFailsAsItsWorkspaceIsStoppedOverItsLoginRunsAgainOnlyWhereItCalledNoTool(t *testing.T) {
	for name, c := range map[string]struct {
		text       string
		unwritable bool // the records take no note of a tool call
		off        bool // the place has no login folders
		stays      bool // the workspace is not stopped after all
		runAgain   bool
		ended      bool // the message says that its login ended it
	}{
		"it called no tool":                          {text: "write the release notes", runAgain: true},
		"it called a tool":                           {text: agentfake.BuiltinToolText, ended: true},
		"it called one and that could not be kept":   {text: agentfake.BuiltinToolText, unwritable: true, ended: true},
		"the workspace goes on":                      {text: "write the release notes", stays: true},
		"it called a tool, and there are no folders": {text: agentfake.BuiltinToolText, off: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := startAdapter(t)
			calls, fails := make(chan struct{}, 8), make(chan struct{})
			var once atomic.Bool
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if once.CompareAndSwap(false, true) {
					calls <- struct{}{}
					<-fails
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			t.Cleanup(model.Close)
			p.failFirst(0)
			p.space.Model.BaseURL = model.URL
			dir := t.TempDir()
			records := bot.NewMessageRecords(dir)
			inbox := t.TempDir()
			writeFile(t, filepath.Join(inbox, "001"), c.text)
			require.NoError(t, records.Create("001", time.Now()))
			var ahead atomic.Int64
			waits := &sleeps{}
			driver, err := bot.NewDriver(bot.DriverConfig{
				Bot: driverBot(agentfake.Harness), Place: p, Messages: bot.NewInbox(inbox, 10*time.Millisecond, waits.sleep, slog.New(slog.DiscardHandler)),
				Records: records, RetryWait: time.Second, LoginFolders: !c.off, Sleep: waits.sleep,
				Now: func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) },
			})
			require.NoError(t, err)
			runUntilCleanup(t, driver)
			<-calls
			require.NoError(t, records.LoginStops())
			if c.unwritable {
				require.NoError(t, os.Chmod(dir, 0o500)) //nolint:gosec // a folder of the test's own
			}
			close(fails)
			if c.unwritable {
				require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonAdapterUnavailable }, 5*time.Second, time.Millisecond)
				require.NoError(t, os.Chmod(dir, 0o700)) //nolint:gosec // as above
				require.NoFileExists(t, filepath.Join(dir, ".acted"))
			}
			record := func() bot.MessageRecord {
				r, err := records.Get("001")
				require.NoError(t, err)
				return r
			}
			if c.runAgain || c.stays {
				require.Eventually(t, func() bool { return driver.Status().Reason == bot.ReasonWaitingForWorkspace }, 5*time.Second, time.Millisecond)
				assert.Empty(t, record().Outcome)
				assert.Empty(t, record().Retry, "nor is the daemon asked of a failure it made")
			}
			if c.runAgain {
				p.restart("restarted-adapter-token-0123456789abcdef")
				require.Eventually(t, func() bool { return record().Outcome != "" }, 5*time.Second, time.Millisecond)
				assert.Equal(t, agent.OutcomeCompleted, record().Outcome)
				assert.Equal(t, c.text, record().Result)
				return
			}
			ahead.Store(int64(time.Minute))
			require.Eventually(t, func() bool { return driver.Status().Failed == 1 }, 5*time.Second, time.Millisecond)
			assert.Equal(t, agent.OutcomeFailed, record().Outcome)
			assert.Equal(t, c.ended, record().LoginEnded)
			if c.off {
				assert.NoFileExists(t, filepath.Join(dir, ".acted"))
			}
		})
	}
}

func TestDriver_KeepsThatATaskCalledATool(t *testing.T) {
	for text, acted := range map[string]bool{agentfake.BuiltinToolText: true, "write the release notes": false} {
		records := bot.NewMessageRecords(t.TempDir())
		runFailingOn(t, records, text, 1, bot.RetryNot)
		require.NoError(t, records.LoginStops())
		_, got, err := records.CutShort("001-m")
		require.NoError(t, err)
		assert.Equal(t, acted, got, text)
	}
}
