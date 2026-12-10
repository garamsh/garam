package bot_test

import (
	"log/slog"
	"os"
	"path/filepath"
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
