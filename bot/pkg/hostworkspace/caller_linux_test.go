package hostworkspace

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvider_CallerBot_NamesTheBotOfAnUnsandboxedRunThatStartedTheCaller(t *testing.T) {
	listener, err := net.Listen("unix", filepath.Join(t.TempDir(), "s"))
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	client, err := net.Dial("unix", listener.Addr().String())
	require.NoError(t, err)
	defer func() { _ = client.Close() }()
	server, err := listener.Accept()
	require.NoError(t, err)
	defer func() { _ = server.Close() }()
	// The caller is this process, and the runner is the one that started it.
	run := &process{done: make(chan struct{}), bot: "ada", runner: &runnerClient{process: runnerProcess{pid: os.Getppid()}}}
	run.made.Unsandboxed = true
	p := &Provider{live: map[v1alpha1.Name]*process{"one": run}}

	bot, ok := p.CallerBot(server)
	assert.True(t, ok)
	assert.Equal(t, "ada", bot)

	// A run in a sandbox starts no caller of the socket.
	run.made.Unsandboxed = false
	_, ok = p.CallerBot(server)
	assert.False(t, ok)
}

func TestCallersBot_TellsNoBotWhereTheCallerIsNoneOrMoreThanOne(t *testing.T) {
	child := exec.Command("sleep", "30")
	require.NoError(t, child.Start())
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	pid := child.Process.Pid

	assert.Equal(t, os.Getpid(), parentOf(pid))
	assert.Equal(t, "ada", callersBot(pid, map[int]string{os.Getpid(): "ada"}))
	assert.Empty(t, callersBot(os.Getpid(), map[int]string{pid: "ada"}))
	assert.Empty(t, callersBot(pid, map[int]string{os.Getpid(): "ada", pid: "kai"}))
}
