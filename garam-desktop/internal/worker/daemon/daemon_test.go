//go:build linux

package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
	workerdaemon "github.com/garamsh/garam/garam-desktop/internal/worker/daemon"
)

func build(t *testing.T, dir, out, pkg string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", out, pkg)
	cmd.Dir = dir
	said, err := cmd.CombinedOutput()
	require.NoError(t, err, "go build: %s", said)
}

// realDaemon runs the built daemon with the fake engine in sandboxes of
// this computer, and holds the lead's bot.
func realDaemon(t *testing.T) *place.Client {
	t.Helper()
	if exec.Command("bwrap", "--ro-bind", "/", "/", "--unshare-all", "--", "true").Run() != nil {
		t.Skip("this computer runs no bubblewrap sandbox")
	}
	// A socket's path is bounded near 100 bytes.
	dir, err := os.MkdirTemp("", "wd")
	require.NoError(t, err)
	t.Cleanup(func() {}) // SPIKEKEEP
	binary, adapter := filepath.Join(dir, "garam-bot"), filepath.Join(dir, "adapter")
	build(t, filepath.Join("..", "..", "..", "..", "bot"), binary, "./cmd/garam-bot")
	build(t, ".", adapter, "../../../testdata/workeradapter")

	home, runtime, declarations := filepath.Join(dir, "home"), filepath.Join(dir, "run"), filepath.Join(dir, "decl")
	for _, d := range []string{home, runtime, declarations} {
		require.NoError(t, os.Mkdir(d, 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(declarations, "class.yaml"), []byte(
		"apiVersion: bot.garam.sh/v1alpha1\nkind: WorkspaceClass\nmetadata: {name: standard}\n"+
			"spec: {provider: host-sandbox, resources: {cpu: '1', memory: 1Gi, disk: 1Gi}}\n"), 0o600))
	socket := filepath.Join(dir, "api.sock")
	var said bytes.Buffer
	daemon := exec.Command(binary, "daemon", "--api-socket", socket, "--declarations-dir", declarations,
		"--bindings-dir", filepath.Join(dir, "bindings"), "--sandbox-entrypoint", adapter, "--sandbox-acp-entrypoint", adapter)
	daemon.Env = append(os.Environ(), "HOME="+home, "XDG_RUNTIME_DIR="+runtime, "XDG_STATE_HOME=", "XDG_CONFIG_HOME=",
		"XDG_DATA_HOME=", "CLAUDE_CONFIG_DIR=", "CODEX_HOME=")
	daemon.Stdout, daemon.Stderr = &said, &said
	daemon.WaitDelay = 5 * time.Second
	require.NoError(t, daemon.Start())
	t.Cleanup(func() {
		_ = daemon.Process.Signal(os.Interrupt)
		_ = daemon.Wait()
		if t.Failed() {
			t.Log(said.String())
		}
	})
	t.Setenv(v1alpha1.SocketEnv, socket)

	client := place.New(place.ClockSleep)
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		assert.NoError(c, client.Check(context.Background()))
	}, 20*time.Second, 100*time.Millisecond)
	lead := v1alpha1.Bot{}
	lead.Name = "lead"
	lead.Spec.Persona = declared.Persona{Role: "Writer"}
	lead.Spec.Agent = declared.Agent{Harness: "opencode", Model: "ollama/x"}
	_, err = client.Create(context.Background(), place.OfBot(lead))
	require.NoError(t, err)
	return client
}

// reads waits until the message id of the side Bot reads as want says.
func reads(t *testing.T, d *workerdaemon.Daemon, sideBot, id string, want func(worker.Progress) bool) worker.Progress {
	t.Helper()
	var got worker.Progress
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		p, err := d.Read(context.Background(), sideBot, id)
		got = p
		if assert.NoError(c, err) {
			assert.True(c, want(p), "%+v", p)
		}
	}, 60*time.Second, 200*time.Millisecond)
	return got
}

// inHand waits until the side Bot's host has a task in hand. Only then
// does the daemon have the host end a message's task.
func inHand(t *testing.T, sideBot string) {
	t.Helper()
	socket := os.Getenv(v1alpha1.SocketEnv)
	local := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
		DisableKeepAlives: true,
	}}
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		said, err := local.Get("http://localhost/daemon/v1alpha1/objects/Bot/" + sideBot)
		if !assert.NoError(c, err) {
			return
		}
		defer func() { _ = said.Body.Close() }()
		var entry v1alpha1.Entry
		assert.NoError(c, json.NewDecoder(said.Body).Decode(&entry))
		assert.True(c, entry.Activity != nil && entry.Activity.Current != nil)
	}, 60*time.Second, 200*time.Millisecond)
}

// TestDaemon runs the contract against the built daemon: a turn taken
// back goes on under its identifier, and one that was ended never runs
// again.
func TestDaemon(t *testing.T) {
	client := realDaemon(t)
	d := workerdaemon.New(client, "Do the work your lead hands you, and answer with what you did.")
	ctx := context.Background()
	w := worker.Worker{SideBot: "worker-0123456789abcdef", Bot: "lead"}
	require.NoError(t, d.Declare(ctx, w))
	began := func(id string) bool {
		m, err := client.Message(ctx, w.SideBot, id)
		return err == nil && m.StartedAt != nil
	}
	running := func(p worker.Progress) bool { return p.Given && !p.Stopped && !p.Ended }

	const held, ended, later = "turn-held-0000001", "turn-ended-000002", "turn-later-000003"
	require.NoError(t, d.Give(ctx, w.SideBot, held, agentfake.HoldText))
	require.Eventually(t, func() bool { return began(held) }, 60*time.Second, 200*time.Millisecond)

	require.NoError(t, d.Suspend(ctx, w.SideBot))
	reads(t, d, w.SideBot, held, func(p worker.Progress) bool { return p.Given && p.Stopped && !p.Ended })
	require.NoError(t, d.Give(ctx, w.SideBot, held, agentfake.HoldText))
	reads(t, d, w.SideBot, held, running)
	inHand(t, w.SideBot)

	require.NoError(t, d.End(ctx, w.SideBot, []string{held, "turn-never-000009"}))
	over := reads(t, d, w.SideBot, held, func(p worker.Progress) bool { return p.Ended })
	assert.Equal(t, worker.WhyEngine, over.Failed)

	// The Bot runs the next turn, and the ended one stays ended.
	require.NoError(t, d.Give(ctx, w.SideBot, later, "what next"))
	done := reads(t, d, w.SideBot, later, func(p worker.Progress) bool { return p.Ended })
	assert.Empty(t, done.Failed)
	assert.Contains(t, done.Result, "what next")
	m, err := client.Message(ctx, w.SideBot, held)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OutcomeCancelled, m.Outcome)

	// One that never began is ended too.
	require.NoError(t, d.Suspend(ctx, w.SideBot))
	require.NoError(t, client.GiveMessage(ctx, w.SideBot, ended, v1alpha1.NewMessage{Content: "never"}))
	require.NoError(t, d.End(ctx, w.SideBot, []string{ended}))
	require.NoError(t, d.Give(ctx, w.SideBot, ended, "never"))
	m, err = client.Message(ctx, w.SideBot, ended)
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OutcomeCancelled, m.Outcome)
	assert.Nil(t, m.StartedAt)

	gone := "worker-fedcba9876543210"
	require.NoError(t, d.Suspend(ctx, gone))
	require.NoError(t, d.End(ctx, gone, []string{held}))
	_, err = d.Read(ctx, gone, held)
	assert.ErrorIs(t, err, worker.ErrGone)
}
