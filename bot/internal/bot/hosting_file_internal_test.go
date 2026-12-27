package bot

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// runFile runs mira from a Bot file with s as its hosting server, and answers the path of its status file
// and what the process logged.
func runFile(t *testing.T, s *hostingStandIn) (status, log string) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "bot.yaml")
	status, log = filepath.Join(dir, "status.json"), filepath.Join(dir, "log")
	require.NoError(t, os.WriteFile(file, assignedBot("mira", "tester"), 0o600))
	logged, err := os.Create(log)
	require.NoError(t, err)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- NewService(Options{
			BotFile: file, StatusFile: status, HeartbeatInterval: 10 * time.Millisecond, Now: time.Now,
			Logger:     slog.New(slog.NewTextHandler(logged, nil)),
			HostingURL: s.server.URL, HostingTrustFile: s.trust, HostingCredentialFile: s.credentialFile,
			// Each wait is cut short, so a refused report is sent again at once.
			Sleep: func(ctx context.Context, _ time.Duration) error { return sleep(ctx, 5*time.Millisecond) },
		}).Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		require.NoError(t, <-done)
		require.NoError(t, logged.Close())
	})
	return status, log
}

func TestRun_ABotOfAFileReportsItsAvailabilityAndAsksForNoAssignment(t *testing.T) {
	s := startStandIn(t)
	runFile(t, s)
	require.Eventually(t, func() bool { return len(s.pathed(availabilityPath("mira"))) > 1 }, 5*time.Second, time.Millisecond)
	for _, r := range s.requests() {
		require.Equal(t, http.MethodPut, r.method)
		require.Equal(t, availabilityPath("mira"), r.path, "HOST-2: its availability alone")
		var report hosting.Report
		require.NoError(t, json.Unmarshal([]byte(r.body), &report))
		require.NoError(t, hosting.CheckReport(report))
		assert.Equal(t, int64(1), report.ObservedGeneration)
	}
}

// A connector of an earlier release serves no hosting interface.
func TestRun_ABotOfAFileRunsOnWhereItsReportIsNotTaken(t *testing.T) {
	s := startStandIn(t)
	s.answer = func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	status, log := runFile(t, s)
	require.Eventually(t, func() bool { return len(s.pathed(availabilityPath("mira"))) > 5 }, 5*time.Second, time.Millisecond)
	assert.NoError(t, Probe(status, time.Now()), "it runs")
	written, err := os.ReadFile(log)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(written), "availability not reported"), "said once, not at every report")
}
