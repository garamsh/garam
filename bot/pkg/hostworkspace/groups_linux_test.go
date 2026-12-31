package hostworkspace

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

const mib uint64 = 1 << 20

// moveMe asks the socket to be moved and says the control group it was in
// before and after. It sends what a caller could hope a runner reads, on the
// request's own line, which is to be refused, and once it was told to go on:
// before that, a byte after the request says the command is over.
func moveMe(socket string) int {
	const hoped = " pid=1 group=conversation memory.max=max\n"
	say := func() { raw, _ := os.ReadFile("/proc/self/cgroup"); fmt.Print(string(raw)) }
	say()
	ask := func(request, after string) (bool, error) {
		conn, err := net.DialTimeout("unix", socket, 5*time.Second)
		if err != nil {
			return false, err
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, request)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		heard := bufio.NewReader(conn)
		for {
			line, err := heard.ReadString('\n')
			if err != nil {
				return false, nil
			}
			if line == guest.SayGo+"\n" {
				_, _ = io.WriteString(conn, after)
				say()

				return true, nil
			}
		}
	}
	if heard, err := ask(guest.AskNow+hoped, ""); err != nil || heard {
		fmt.Fprintln(os.Stderr, "a request that says more was heard:", err)
		return exitFailed
	}
	if heard, err := ask(guest.AskNow+"\n", hoped); err != nil || !heard {
		fmt.Fprintln(os.Stderr, "the request was not heard:", err)
		return exitFailed
	}

	return 0
}

// joinMe asks the socket to join the conversation's group and says the
// control group it was in before and after.
func joinMe(socket string) int {
	say := func() { raw, _ := os.ReadFile("/proc/self/cgroup"); fmt.Print(string(raw)) }
	say()
	conn, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailed
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.WriteString(conn, guest.AskJoin+"\n")
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || line != guest.SayGo+"\n" {
		fmt.Fprintln(os.Stderr, "the request was not heard:", line, err)
		return exitFailed
	}
	say()

	return 0
}

// requireUnits skips a test where the person's service manager starts no
// delegated unit, unless GARAM_BOT_REQUIRE_CGROUPS says it must, as CI does.
func requireUnits(t *testing.T) {
	t.Helper()
	requireSandbox(t)
	out, err := exec.Command("systemd-run", "--user", "--wait", "--collect", "--quiet", "-p", "Delegate=yes", "--", "true").CombinedOutput()
	if err == nil {
		return
	}
	if os.Getenv("GARAM_BOT_REQUIRE_CGROUPS") != "" {
		t.Fatalf("GARAM_BOT_REQUIRE_CGROUPS is set but no delegated unit starts: %v: %s", err, out)
	}
	t.Skipf("no delegated unit starts here: %v: %s", err, out)
}

// runnerProperties are what the package's runner unit sets of its process,
// so that the test's unit is held to the same.
func runnerProperties(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "packaging", "garam-bot-runner@.service"))
	require.NoError(t, err)
	_, service, ok := strings.Cut(string(raw), "\n[Service]\n")
	require.True(t, ok)
	var properties []string
	for line := range strings.Lines(service) {
		line = strings.TrimSpace(line)
		name, _, is := strings.Cut(line, "=")
		if is && !strings.HasPrefix(name, "#") && name != "Slice" && name != "ExecStart" {
			properties = append(properties, "--property="+line)
		}
	}

	return properties
}

// limitedUnits are units of the test's own, each a runner held to what the
// provider asked for, and ended with the test.
type limitedUnits struct {
	prefix string
	mu     sync.Mutex
	names  map[string]string
}

func limitedConfig(t *testing.T, limits Limits) (Config, *limitedUnits) {
	t.Helper()
	requireUnits(t)
	cfg := testConfig(t)
	u := &limitedUnits{prefix: "garam-test-" + strings.ToLower(rand.Text()[:8]) + "-", names: map[string]string{}}
	helper, runners, properties := cfg.Helper, cfg.RunnersDir, runnerProperties(t)
	cfg.Limits = fixed(limits)
	// As the daemon does, on a unit that started.
	cfg.LimitUnit = func(ctx context.Context, id string, bound Bound) error {
		u.mu.Lock()
		defer u.mu.Unlock()
		out, err := exec.CommandContext(ctx, "systemctl", "--user", "set-property", "--runtime", "--", u.names[id], //nolint:gosec // the test's own unit
			"MemoryMax="+strconv.FormatUint(bound.Memory, 10), "MemorySwapMax=0").CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemctl set-property: %w: %s", err, out)
		}
		return nil
	}
	started := 0
	cfg.StartRunner = func(ctx context.Context, id string) error {
		u.mu.Lock()
		defer u.mu.Unlock()
		started++
		name := u.prefix + strconv.Itoa(started) + ".service"
		args := append([]string{"--user", "--collect", "--quiet", "--unit=" + name}, properties...)
		args = append(args, "--", helper, "workspace-runner", "--dir", filepath.Join(runners, id))
		out, err := exec.CommandContext(ctx, "systemd-run", args...).CombinedOutput() //nolint:gosec // the test's own
		if err != nil {
			return fmt.Errorf("systemd-run: %w: %s", err, out)
		}
		u.names[id] = name
		t.Cleanup(func() { _ = exec.Command("systemctl", "--user", "stop", "--", name).Run() }) //nolint:gosec // the test's own unit
		return nil
	}

	return cfg, u
}

// group is the control group of the workspace's unit on the host.
func (u *limitedUnits) group(t *testing.T, p *Provider, name v1alpha1.Name) string {
	t.Helper()
	u.mu.Lock()
	unit := u.names[p.cfg.runnerID(name)]
	u.mu.Unlock()
	out, err := exec.Command("systemctl", "--user", "show", "--property=ControlGroup", "--value", "--", unit).Output() //nolint:gosec // the test's own unit
	require.NoError(t, err)
	group := strings.TrimSpace(string(out))
	require.NotEmpty(t, group)

	return filepath.Join(cgroupRoot, group)
}

// score is the oom_score_adj a process of the workspace reads of itself.
func score(t *testing.T, p *Provider, argv ...string) int {
	t.Helper()
	code, out := run(t, p, "one", argv...)
	require.Zero(t, code, out)
	n, err := strconv.Atoi(strings.TrimSpace(out))
	require.NoError(t, err)

	return n
}

// kinds are the kinds of what the workspace's runner kept as ended for memory.
func kinds(t *testing.T, p *Provider) []string {
	t.Helper()
	stops, err := p.MemoryStops("one")
	require.NoError(t, err)
	var kinds []string
	for _, stop := range stops {
		kinds = append(kinds, stop.Kind)
	}

	return kinds
}

// commandGroups are the groups of single commands in the unit's group.
func commandGroups(t *testing.T, unit string) []string {
	t.Helper()
	all, err := filepath.Glob(filepath.Join(unit, commandGroup+"*"))
	require.NoError(t, err)
	var own []string
	for _, dir := range all {
		if filepath.Base(dir) != restGroup {
			own = append(own, dir)
		}
	}

	return own
}

func held(t *testing.T, dir, file string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, file))
	require.NoError(t, err)

	return strings.TrimSpace(string(raw))
}

func smallLimits() Limits {
	return Limits{
		All: 2048 * mib, Bot: Bound{Memory: 1024 * mib, CPUs: 2},
		Conversation: 400 * mib, Command: Bound{Memory: 60 * mib, CPUs: 1},
	}
}

// roomy states more than the test's limits, which alone hold the unit.
var roomy = v1alpha1.Spec{Resources: v1alpha1.Resources{CPU: 4, MemoryBytes: 4096 * mib, DiskBytes: 1024 * mib}}

// eats holds 150 MB at once: tail keeps a line that does not end.
const eats = "head -c 150000000 /dev/zero | tail >/dev/null"

func TestGroups_ACommandPastItsLimitEndsAndTheConversationLives(t *testing.T) {
	cfg, u := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	code, out := run(t, p, "one", "sh", "-c", eats)
	require.Zero(t, code, "control: the conversation holds what a command does not: %s", out)
	code, out = run(t, p, "one", guest.ShellPath, "head -c 10000000 /dev/zero | tail >/dev/null")
	require.Zero(t, code, "control: a command within its limit: %s", out)

	code, _ = run(t, p, "one", guest.ShellPath, eats)

	assert.NotZero(t, code, "a command past its limit ends")
	code, out = run(t, p, "one", "echo", "on")
	assert.Zero(t, code)
	assert.Equal(t, "on\n", out)
	assert.Equal(t, v1alpha1.PhaseRunning, phaseOf(t, p, "one"))
	unit := u.group(t, p, "one")
	assert.Equal(t, strconv.FormatUint(400*mib, 10), held(t, filepath.Join(unit, conversationGroup), "memory.max"))
	groups := commandGroups(t, unit)
	require.NotEmpty(t, groups)
	assert.Equal(t, strconv.FormatUint(60*mib, 10), held(t, groups[len(groups)-1], "memory.max"))
	assert.Equal(t, "1", held(t, groups[len(groups)-1], "memory.oom.group"))
}

func TestGroups_WhatEndedForMemoryIsToldAndKept(t *testing.T) {
	cfg, _ := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	code, out := run(t, p, "one", guest.ShellPath, "true")
	require.Zero(t, code, out)
	code, out = run(t, p, "one", guest.ShellPath, "kill -KILL $$")
	require.EqualValues(t, 137, code, out)
	assert.NotContains(t, out, "garam:", "control: a command ended for something else is told of no limit")
	require.Empty(t, kinds(t, p), "control: nothing was ended for memory")

	code, out = run(t, p, "one", guest.ShellPath, eats)

	assert.EqualValues(t, 137, code)
	assert.Contains(t, out, "garam: this command was ended, as it reached the memory limit of one command (60 MiB)")
	assert.Equal(t, []string{MemoryStopCommand}, kinds(t, p))

	// Past what the conversation holds, outside any command's group, by one
	// process: another that allocates while the first is being freed has
	// the kernel end more of the sandbox than the one that ate.
	code, _ = run(t, p, "one", "tail", "/dev/zero")

	assert.NotZero(t, code)
	assert.Eventually(t, func() bool {
		return slices.Equal([]string{MemoryStopCommand, MemoryStopTurn}, kinds(t, p))
	}, 5*time.Second, 50*time.Millisecond, "kept: %v", kinds(t, p))
	code, out = run(t, p, "one", "echo", "on")
	assert.Zero(t, code, out)
	assert.Equal(t, v1alpha1.PhaseRunning, phaseOf(t, p, "one"))
}

func TestGroups_ACommandIsRankedAboveTheConversationAndKeepsItsTemporaryFilesOnDisk(t *testing.T) {
	cfg, _ := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	assert.Equal(t, conversationScore, score(t, p, "cat", "/proc/self/oom_score_adj"))
	assert.Equal(t, 700, score(t, p, guest.ShellPath, "cat /proc/self/oom_score_adj"))
	code, out := run(t, p, "one", guest.ShellPath, `echo x >"${TMPDIR:-/tmp}/left"`)
	require.Zero(t, code, out)
	// The sandbox's /tmp is a folder of the workspace's on disk.
	assert.FileExists(t, filepath.Join(cfg.dir("one"), "scratch", "tmp", "left"))
}

// countSignals says how often this process was sent SIGTERM, having made
// ready once it hears it.
func countSignals(ready string) int {
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGTERM)
	if err := os.WriteFile(ready, nil, 0o600); err != nil {
		return exitFailed
	}
	count := 0
	for end := time.After(time.Second); ; {
		select {
		case <-signals:
			count++
		case <-end:
			fmt.Println(count)
			return 0
		}
	}
}

// endMe is moved, says its command is over while it keeps the connection,
// and says whether the runner closed it.
func endMe(socket string) int {
	conn, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFailed
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = io.WriteString(conn, guest.AskNow+"\n")
	said := bufio.NewReader(conn)
	for line := ""; line != guest.SayGo+"\n"; {
		if line, err = said.ReadString('\n'); err != nil {
			return exitFailed
		}
	}
	_, _ = io.WriteString(conn, "\nand more\n")
	_, err = io.Copy(io.Discard, conn)
	fmt.Println("closed:", !errors.Is(err, os.ErrDeadlineExceeded))

	return 0
}

func TestGroups_ASignalReachesACommandOnce(t *testing.T) {
	cfg, _ := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	for name, to := range map[string]string{"to the engine's process group": "-- -$w", "to the wrapper alone": "$w"} {
		t.Run(name, func(t *testing.T) {
			code, out := run(t, p, "one", "bash", "-c", `rm -f /tmp/ready
setsid `+guest.ShellPath+` 'exec `+guestHelperPath+` count-signals /tmp/ready' >/tmp/n &
w=$!
until test -e /tmp/ready; do sleep 0.05; done
kill -TERM `+to+`
wait $w
cat /tmp/n`)

			assert.Zero(t, code, out)
			assert.Equal(t, "1\n", out)
		})
	}
}

// Where the runner divides no unit, as where limits are off, nothing ends
// what a cancelled command leaves, so the command stays in the group the
// engine cancels it by.
func TestGroups_WhereNothingIsDividedACommandStaysInTheEnginesGroup(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	limits := smallLimits()
	cfg.Limits = fixed(limits)
	// A runner that is no unit's, and so not alone in its control group.
	helper, runners := cfg.Helper, cfg.RunnersDir
	cfg.StartRunner = func(_ context.Context, id string) error {
		runner := exec.Command(helper, "workspace-runner", "--dir", filepath.Join(runners, id)) //nolint:gosec // the test's own
		if err := runner.Start(); err != nil {
			return err
		}
		t.Cleanup(func() { _ = runner.Process.Kill(); _ = runner.Wait() })
		return nil
	}
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	code, out := run(t, p, "one", "bash", "-c", `setsid `+guest.ShellPath+` 'sleep 60 >/dev/null 2>&1 & echo $! >/tmp/pid; wait' >/dev/null 2>&1 &
w=$!
until test -s /tmp/pid; do sleep 0.05; done
{ kill -KILL -- -$w || echo "no group"
wait $w; } 2>/dev/null
for i in $(seq 50); do kill -0 $(cat /tmp/pid) 2>/dev/null || { echo gone; exit; }; sleep 0.1; done; echo runs`)
	require.Zero(t, code, out)
	assert.Equal(t, "gone\n", out)

	code, out = run(t, p, "one", "bash", "-c", `rm -f /tmp/ready
setsid `+guest.ShellPath+` 'exec `+guestHelperPath+` count-signals /tmp/ready' >/tmp/n &
w=$!
until test -e /tmp/ready; do sleep 0.05; done
kill -TERM -- -$w
wait $w
cat /tmp/n`)
	require.Zero(t, code, out)
	assert.Equal(t, "1\n", out)
}

func TestGroups_ACancelledCommandEndsWhole(t *testing.T) {
	cfg, _ := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)
	// What the line started is gone within 5 s, or runs.
	const left = `for i in $(seq 50); do kill -0 $(cat /tmp/pid) 2>/dev/null || { echo gone; exit; }; sleep 0.1; done; echo runs`

	code, out := run(t, p, "one", "bash", "-c", `setsid `+guest.ShellPath+` 'sleep 60 >/dev/null 2>&1 & echo $! >/tmp/pid; wait' >/dev/null 2>&1 &
w=$!
until test -s /tmp/pid; do sleep 0.05; done
{ kill -KILL -- -$w || echo "no group"
wait $w; } 2>/dev/null
`+left)
	require.Zero(t, code, out)
	assert.Equal(t, "gone\n", out)

	code, out = run(t, p, "one", "bash", "-c", guest.ShellPath+` 'sleep 60 >/dev/null 2>&1 & echo $! >/tmp/pid'
`+left)
	require.Zero(t, code, out)
	assert.Equal(t, "runs\n", out, "a command that ended keeps what it left running")
}

func TestGroups_TheFirstByteEndsWhatIsFollowed(t *testing.T) {
	cfg, _ := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	code, out := run(t, p, "one", guestHelperPath, "end-me", guest.MoveDir+"/"+moveSocketName)

	require.Zero(t, code, out)
	assert.Equal(t, "closed: true\n", out)
}

func TestGroups_ASandboxedProcessCannotGoBackNorChangeALimit(t *testing.T) {
	cfg, u := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)
	socket := guest.MoveDir + "/" + moveSocketName

	code, out := run(t, p, "one", guestHelperPath, "move-me", socket)
	require.Zero(t, code, out)
	before, after, _ := strings.Cut(strings.TrimSpace(out), "\n")
	assert.Equal(t, "0::/../"+conversationGroup, before, "control: it starts in the conversation's group")
	assert.Contains(t, after, commandGroup, "it is moved to a group of a command's")

	code, out = run(t, p, "one", guest.ShellPath, "cat /proc/self/cgroup; "+guestHelperPath+" move-me "+socket)
	require.Zero(t, code, out)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 3, out)
	assert.Contains(t, lines[0], commandGroup)
	assert.Equal(t, []string{lines[0], lines[0]}, lines[1:], "asking again from a command's group moves nothing")

	code, out = run(t, p, "one", guest.ShellPath, guestHelperPath+" join-me "+socket)
	require.Zero(t, code, out)
	lines = strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2, out)
	assert.Contains(t, lines[0], commandGroup)
	assert.Equal(t, lines[0], lines[1], "no command leaves its limit for the conversation's")

	code, _ = run(t, p, "one", "test", "!", "-e", cgroupRoot)
	assert.Zero(t, code, "no control group file is in the sandbox")
	unit := u.group(t, p, "one")
	assert.Equal(t, strconv.FormatUint(400*mib, 10), held(t, filepath.Join(unit, conversationGroup), "memory.max"))
	for _, dir := range commandGroups(t, unit) {
		assert.Equal(t, strconv.FormatUint(60*mib, 10), held(t, dir, "memory.max"))
	}
}

func TestGroups_WhatKeepsTheWorkspaceIsOutsideTheConversationsGroup(t *testing.T) {
	cfg, u := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)
	unit := u.group(t, p, "one")

	// The runner, the sandbox, its helper and the entrypoint, in no group
	// that has a limit of its own.
	// What would join does it a moment after it starts.
	assert.Never(t, func() bool {
		return held(t, filepath.Join(unit, conversationGroup), "cgroup.procs") != ""
	}, time.Second, 50*time.Millisecond)
	assert.NotEmpty(t, held(t, filepath.Join(unit, sandboxGroup), "cgroup.procs"))
	assert.Equal(t, "max", held(t, filepath.Join(unit, sandboxGroup), "memory.max"))
}

func TestGroups_AProcessOfAnotherUnitIsNotMoved(t *testing.T) {
	cfg, u := limitedConfig(t, smallLimits())
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)
	socket := filepath.Join(p.cfg.runnerDir("one"), moveDirName, moveSocketName)

	out, err := exec.Command(cfg.Helper, "move-me", socket).CombinedOutput() //nolint:gosec // the test's own binary
	require.NoError(t, err, "%s", out)

	before, after, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	assert.Equal(t, before, after)

	out, err = exec.Command(cfg.Helper, "join-me", socket).CombinedOutput() //nolint:gosec // the test's own binary
	require.NoError(t, err, "%s", out)

	before, after, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
	assert.Equal(t, before, after)
	assert.Empty(t, commandGroups(t, u.group(t, p, "one")))
}

func TestGroups_ManyCommandsAtOnceMakeNoMoreGroupsThanTheMost(t *testing.T) {
	limits := smallLimits()
	limits.Conversation = 1024 * mib
	limits.Bot.Memory = 2048 * mib
	cfg, u := limitedConfig(t, limits)
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)
	unit := u.group(t, p, "one")
	commands := maxCommandGroups + 6
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = p.Exec(t.Context(), "one", v1alpha1.ExecRequest{
			Command: []string{"sh", "-c", fmt.Sprintf("for i in $(seq %d); do %s 'sleep 8' & sleep 0.05; done; wait", commands, guest.ShellPath)},
			Timeout: time.Minute,
		})
	}()

	require.Eventually(t, func() bool {
		rest, err := os.ReadFile(filepath.Join(unit, restGroup, "cgroup.procs"))
		return err == nil && len(rest) > 0 && len(commandGroups(t, unit)) == maxCommandGroups
	}, 30*time.Second, 50*time.Millisecond, "the commands past the most share a group")
	assert.Equal(t, strconv.FormatUint(60*mib, 10), held(t, filepath.Join(unit, restGroup), "memory.max"), "which is limited as one command")
	<-done

	code, out := run(t, p, "one", guest.ShellPath, "true")
	require.Zero(t, code, out)
	assert.Len(t, commandGroups(t, unit), 1, "the groups that ended are removed")
}

// A runner of before the limits runs on with none when a place that has
// them takes it over, and the workspace's next start has them.
func TestGroups_ARunnerOfBeforeRunsOnAndTheNextStartHasGroups(t *testing.T) {
	cfg, u := outlivedConfig(t)
	before := newTestProvider(t, cfg)
	running(t, before, "one", v1alpha1.Spec{})
	sleeps(t, before, "one")
	processes := sandboxProcesses(t, runOf(before, "one"))
	require.NoError(t, before.Close())
	limits, held := smallLimits(), []string{}
	cfg.Limits = fixed(limits)
	cfg.LimitUnit = func(_ context.Context, id string, _ Bound) error {
		held = append(held, id)
		return nil
	}

	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})

	assert.Equal(t, processes, sandboxProcesses(t, runOf(p, "one")), "what ran runs on")
	assert.Empty(t, held, "its unit is not limited")
	code, _ := run(t, p, "one", "test", "-e", guest.ShellPath)
	assert.NotZero(t, code)
	require.Len(t, u.all(), 1)

	_, err := p.Stop(t.Context(), "one", 5*time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseStopped)
	_, err = p.Start(t.Context(), "one")
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)

	assert.Equal(t, []string{p.cfg.runnerID("one")}, held)
	code, out := run(t, p, "one", guest.ShellPath, "echo on")
	assert.Zero(t, code, out)
	assert.Equal(t, "on\n", out)
	// This runner is no unit's: it shares its group with the test, so it
	// divides none, and the command runs all the same.
	mine, err := groupOf(os.Getpid())
	require.NoError(t, err)
	theirs, err := groupOf(u.all()[1].cmd.Process.Pid)
	require.NoError(t, err)
	assert.Equal(t, mine, theirs, "a runner that is not alone in its group stays in it")
}

// Where limits are required, a workspace whose unit is not held does not
// start, and does once its unit is.
func TestLimitUnit_StartsNoneUnheldWhereLimitsAreRequired(t *testing.T) {
	for _, required := range []bool{false, true} {
		t.Run(fmt.Sprintf("required=%t", required), func(t *testing.T) {
			cfg, _ := outlivedConfig(t)
			var refuses atomic.Bool
			refuses.Store(true)
			cfg.Limits, cfg.LimitsRequired = fixed(smallLimits()), required
			cfg.LimitUnit = func(context.Context, string, Bound) error {
				if refuses.Load() {
					return errors.New("the system refused")
				}
				return nil
			}
			p := newTestProvider(t, cfg)
			if !required {
				running(t, p, "one", v1alpha1.Spec{})
				return
			}
			_, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources})
			require.NoError(t, err)
			waitPhase(t, p, "one", v1alpha1.PhaseFailed)

			refuses.Store(false)
			_, err = p.Start(t.Context(), "one")
			require.NoError(t, err)
			waitPhase(t, p, "one", v1alpha1.PhaseRunning)
		})
	}
	cfg, _ := outlivedConfig(t)
	cfg.LimitsRequired = true
	p := newTestProvider(t, cfg)
	_, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseFailed)
}

// roomLimits are smallLimits with a big command of 200 MiB.
func roomLimits() Limits {
	limits := smallLimits()
	limits.Big = Bound{Memory: 200 * mib, CPUs: 1}

	return limits
}

// toolLine is a command line of the shape the shell tool gives, which runs
// line. run writes the snapshot it reads.
func toolLine(t *testing.T, p *Provider, line string) string {
	t.Helper()
	code, out := run(t, p, "one", "sh", "-c", "mkdir -p /tmp/shell-snapshots && : >/tmp/shell-snapshots/snapshot-t")
	require.Zero(t, code, out)

	return "source /tmp/shell-snapshots/snapshot-t; " + line
}

// roomFor is a provider whose commands ask a Room for room, where used is
// what the Bots read as using.
func roomFor(t *testing.T, used *atomic.Uint64) *Provider {
	t.Helper()
	limits := roomLimits()
	cfg, _ := limitedConfig(t, limits)
	room := NewRoom(fixed(limits), RoomReadings{
		Used:      func() (uint64, error) { return used.Load(), nil },
		Available: func() (uint64, error) { return 1 << 40, nil },
	}, slog.New(slog.DiscardHandler))
	room.look, room.usualWaits = 50*time.Millisecond, time.Second
	cfg.Room = filepath.Join(shortDir(t), "room.sock")
	require.NoError(t, room.Serve(t.Context(), cfg.Room))
	p := newTestProvider(t, cfg)
	running(t, p, "one", roomy)

	return p
}

func TestGroups_ABigCommandHasTheBigLimit(t *testing.T) {
	p := roomFor(t, &atomic.Uint64{})

	code, out := run(t, p, "one", guest.ShellPath, eats)
	assert.EqualValues(t, 137, code, "control: it does not fit a usual command")
	assert.Contains(t, out, "; `garam-big <command>` runs it with up to 200 MiB")

	code, out = run(t, p, "one", guest.ShellPath, guest.BigName+" sh -c '"+eats+" && echo fitted'")
	assert.Zero(t, code, out)
	assert.Equal(t, "fitted\n", out)
}

func TestGroups_ACommandWaitsForRoomAndOthersDoNot(t *testing.T) {
	used := &atomic.Uint64{}
	p := roomFor(t, used)
	// Room for one big command and no second.
	used.Store(2048*mib - 250*mib)

	code, out := run(t, p, "one", "bash", "-c", guest.ShellPath+` '`+guest.BigName+` sh -c "touch /tmp/first; until test -e /tmp/release; do sleep 0.05; done; rm /tmp/first"' &
until test -e /tmp/first; do sleep 0.05; done
`+guest.ShellPath+` '`+guest.BigName+` sh -c "test ! -e /tmp/first && echo after"' >/tmp/second 2>&1 &
s=$!
until test -s /tmp/second; do sleep 0.05; done
sleep 0.5
kill -0 $s && echo waits
touch /tmp/release
wait $s
cat /tmp/second`)

	require.Zero(t, code, out)
	assert.Contains(t, out, "waits\ngaram: waiting for memory")
	assert.Contains(t, out, "\nafter\n")

	// A line of the shell tool is not run where nothing frees up while a
	// command that waited for room runs, and any other line starts at once.
	used.Store(2048 * mib)
	line := toolLine(t, p, "echo ran")
	code, out = run(t, p, "one", "bash", "-c", guest.ShellPath+` '`+guest.BigName+` sh -c "touch /tmp/held; sleep 30" >/dev/null 2>&1' &
until test -e /tmp/held; do sleep 0.05; done
`+guest.ShellPath+` 'echo at once'
`+guest.ShellPath+` '`+line+`'
echo $?
kill %1`)

	require.Zero(t, code, out)
	assert.Contains(t, out, "at once\n")
	assert.Contains(t, out, "it was not run, try again later\n")
	assert.Contains(t, out, "\n75\n")
	assert.NotContains(t, out, "ran\n")
}

func TestGroups_ACommandCancelledWhileItWaitsNeverRuns(t *testing.T) {
	used := &atomic.Uint64{}
	p := roomFor(t, used)
	used.Store(2048 * mib)

	code, out := run(t, p, "one", "bash", "-c", guest.ShellPath+` '`+guest.BigName+` sh -c "touch /tmp/held; until test -e /tmp/release; do sleep 0.05; done" >/dev/null 2>&1' &
until test -e /tmp/held; do sleep 0.05; done
setsid `+guest.ShellPath+` '`+guest.BigName+` touch /tmp/ran' >/dev/null 2>/tmp/said &
w=$!
until grep -qs "waiting for memory" /tmp/said; do sleep 0.05; done
{ kill -KILL -- -$w || echo "no group"
wait $w; } 2>/dev/null
touch /tmp/release
wait %1
sleep 1.5
test -e /tmp/ran && echo ran || echo never`)

	require.Zero(t, code, out)
	assert.Equal(t, "never\n", out)
}
