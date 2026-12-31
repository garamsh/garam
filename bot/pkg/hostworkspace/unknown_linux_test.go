package hostworkspace

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// standInRunner serves at socket what a runner does that ends: it gives no lease. says is what it answers of
// its sandbox: "open", "sandboxed", or nothing, for one that does not answer.
func standInRunner(socket, says string) int {
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return 1
	}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch {
		case req.URL.Path != runnerVersionPath:
			w.WriteHeader(http.StatusConflict)
		case says == "nothing":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			writeJSON(w, runnerVersion{Protocol: RunnerProtocol, Unsandboxed: says == "open"})
		}
	})}
	_ = server.Serve(listener)

	return 1
}

// A run that ends is not known to have ended until it has, so one with no sandbox, or one that may be,
// counts as open.
func TestTakeOver_ARunThatIsEndingCountsAsItsRunnerOrItsRecordSays(t *testing.T) {
	const other = "another"
	cases := map[string]struct {
		says   string
		record bool
		spec   v1alpha1.Spec
		bot    bool
		others bool
	}{
		"its runner says it has no sandbox":   {says: "open", record: true, spec: unisolatedSpec(openBot), bot: true},
		"its runner says it has a sandbox":    {says: "sandboxed", record: true, spec: unisolatedSpec(openBot)},
		"its record asks for no sandbox":      {says: "nothing", record: true, spec: unisolatedSpec(openBot), bot: true},
		"its record asks for a sandbox":       {says: "nothing", record: true, spec: v1alpha1.Spec{Resources: resources}},
		"nothing says of it, nor of whose it": {says: "nothing", bot: true, others: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := shortDir(t)
			cfg := Config{
				Place: "test", StateDir: filepath.Join(root, "state"), RuntimeDir: filepath.Join(root, "run"),
				RunnersDir: filepath.Join(root, "runners"), StartRunner: func(context.Context, string) error { return nil },
			}
			p := &Provider{cfg: cfg, log: slog.New(slog.DiscardHandler), live: map[v1alpha1.Name]*process{}}
			require.NoError(t, os.MkdirAll(p.cfg.runnerDir("one"), 0o700))
			if c.record {
				require.NoError(t, os.MkdirAll(p.cfg.dir("one"), 0o700))
				require.NoError(t, p.cfg.save("one", record{Spec: c.spec, Running: true}))
			}
			socket := filepath.Join(p.cfg.runnerDir("one"), runnerSocketName)
			self, err := os.Executable()
			require.NoError(t, err)
			// A process of its own: what takes a runner over holds its process, and kills it in the end.
			runner := exec.Command(self, "stand-in-runner", socket, c.says)
			require.NoError(t, runner.Start())
			t.Cleanup(func() {
				_ = runner.Process.Kill()
				_ = runner.Wait()
			})
			// The socket's file is there before its listener takes a connection, so one is made.
			require.Eventually(t, func() bool {
				conn, err := net.Dial("unix", socket)
				if err != nil {
					return false
				}
				return conn.Close() == nil
			}, 10*time.Second, time.Millisecond)

			require.NotNil(t, p.takeOver("one"))

			assert.Equal(t, c.bot, p.RunsOpen(openBot))
			assert.Equal(t, c.others, p.RunsOpen(other))
			assert.Equal(t, c.bot, p.AnyRunsOpen())
		})
	}
}

func TestRunsOpen_ARunWhoseRunnerCannotBeHeldCountsForAsLongAsItMayLast(t *testing.T) {
	p := &Provider{unheld: []unheldRun{{bot: openBot, until: time.Now().Add(time.Hour)}, {bot: "gone", until: time.Now()}}}

	assert.True(t, p.RunsOpen(openBot))
	assert.False(t, p.RunsOpen("gone"))
}
