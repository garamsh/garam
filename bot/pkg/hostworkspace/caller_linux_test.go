package hostworkspace

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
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
	assert.Equal(t, "ada", callersBot(pid, map[int]string{os.Getpid(): "ada"}, groupOf))
	assert.Empty(t, callersBot(os.Getpid(), map[int]string{pid: "ada"}, groupOf))
	assert.Empty(t, callersBot(pid, map[int]string{os.Getpid(): "ada", pid: "kai"}, groupOf))
}

// The runner's own unit tells the Bot of a caller that the runner is no ancestor of.
func TestCallersBot_NamesTheBotOfTheRunnersControlGroup(t *testing.T) {
	// No process has this number, so no walk up from the caller reaches it.
	const runner = 1 << 30
	child := exec.Command("sleep", "30")
	require.NoError(t, child.Start())
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	in := func(caller string) func(int) (string, error) {
		return func(pid int) (string, error) {
			switch pid {
			case runner:
				return "/user/run-ada/" + sandboxGroup, nil
			case child.Process.Pid:
				return caller, nil
			default:
				return "/user/daemon", nil
			}
		}
	}
	runners := map[int]string{runner: "ada"}

	assert.Equal(t, "ada", callersBot(child.Process.Pid, runners, in("/user/run-ada/command-1")))
	assert.Empty(t, callersBot(child.Process.Pid, runners, in("/user/run-adam")), "another unit's")
}

func TestProvider_BotOf_TellsNoneOfACallerThatEndedOrThatItHoldsByNumber(t *testing.T) {
	child := exec.Command("sleep", "30")
	require.NoError(t, child.Start())
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	pidfd, err := unix.PidfdOpen(child.Process.Pid, 0)
	require.NoError(t, err)
	defer func() { _ = unix.Close(pidfd) }()
	run := &process{done: make(chan struct{}), bot: "ada", runner: &runnerClient{process: runnerProcess{pid: os.Getpid()}}}
	run.made.Unsandboxed = true
	p := &Provider{live: map[v1alpha1.Name]*process{"one": run}}
	held := peer{pid: child.Process.Pid, pidfd: pidfd}

	bot, ok := p.botOf(held)
	require.True(t, ok, "control: a running caller held by its own descriptor")
	require.Equal(t, "ada", bot)
	byNumber := held
	byNumber.byNumber = true
	_, ok = p.botOf(byNumber)
	assert.False(t, ok, "held by its number")

	// Ended and not yet waited for, so that its number and its parent are still read.
	require.NoError(t, child.Process.Kill())
	require.Eventually(t, func() bool { return ended(pidfd) }, time.Minute, time.Millisecond)
	_, ok = p.botOf(held)
	assert.False(t, ok, "it ended")
}
