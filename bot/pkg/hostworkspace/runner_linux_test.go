package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// runOf is the workspace's run in p.
func runOf(p *Provider, name v1alpha1.Name) *process {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.live[name]
}

// sandboxProcesses are the processes of the run's sandbox as the host numbers them, each with when it
// started, which tells it from a later one of its number.
func sandboxProcesses(t *testing.T, run *process) map[int]string {
	t.Helper()
	var state runnerState
	require.NoError(t, run.runner.ask(t.Context(), http.MethodGet, runnerStatePath, nil, nil, &state))
	require.NotZero(t, state.PID)
	children := map[int][]int{}
	all, err := filepath.Glob("/proc/[0-9]*/stat")
	require.NoError(t, err)
	for _, path := range all {
		pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
		if parent, _, ok := statOf(pid); ok {
			children[parent] = append(children[parent], pid)
		}
	}
	found := map[int]string{}
	for next := []int{state.PID}; len(next) > 0; next = next[1:] {
		if _, started, ok := statOf(next[0]); ok {
			found[next[0]] = started
		}
		next = append(next, children[next[0]]...)
	}

	return found
}

// statOf is the parent and the start time of a process that has not ended.
func statOf(pid int) (parent int, started string, ok bool) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, "", false
	}
	_, rest, _ := strings.Cut(string(raw), ") ")
	fields := strings.Fields(rest)
	if len(fields) < 20 || fields[0] == "Z" || fields[0] == "X" {
		return 0, "", false
	}
	parent, _ = strconv.Atoi(fields[1])

	return parent, fields[19], true
}

func left(processes map[int]string) int {
	n := 0
	for pid, started := range processes {
		if _, now, ok := statOf(pid); ok && now == started {
			n++
		}
	}

	return n
}

// sleeps starts a program in the workspace that outlives the call.
func sleeps(t *testing.T, p *Provider, name v1alpha1.Name) {
	t.Helper()
	code, out := run(t, p, name, "sh", "-c", "setsid sleep 300 >/dev/null 2>&1 </dev/null &")
	require.Zero(t, code, out)
}

func TestRunner_KilledLeavesNothingOfItsSandbox(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.PublicNetwork = true
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})
	sleeps(t, p, "one")
	was := runOf(p, "one")
	processes := sandboxProcesses(t, was)
	require.GreaterOrEqual(t, left(processes), 5, "two bubblewraps, the helper, the adapter and the program")

	was.runner.process.kill()
	require.Eventually(t, func() bool { return left(processes) == 0 }, 5*time.Second, 5*time.Millisecond)
	waitPhase(t, p, "one", v1alpha1.PhaseFailed)
	ws, err := p.Get(t.Context(), "one")
	require.NoError(t, err)
	assert.Contains(t, ws.Status.Reason, "its runner ended")
	assert.NoFileExists(t, cfg.controlSocket("one"))
	assert.NoDirExists(t, cfg.egressDir("one"))

	_, err = p.Start(t.Context(), "one")
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseRunning)
}

func TestRunner_EndsItsSandboxOnceNobodyHoldsTheLease(t *testing.T) {
	requireSandbox(t)
	const lease = time.Second
	p := newTestProvider(t, testConfig(t))
	inProcess(p, func(r *runner) { r.lease = lease })
	running(t, p, "one", v1alpha1.Spec{})
	sleeps(t, p, "one")
	run := runOf(p, "one")
	processes := sandboxProcesses(t, run)
	time.Sleep(2 * lease)
	require.NotZero(t, left(processes), "it is held")

	run.runner.close()
	time.Sleep(lease / 2)
	again, err := takeLease(t.Context(), run.runner.calls.socket)
	require.NoError(t, err)
	time.Sleep(2 * lease)
	require.NotZero(t, left(processes), "another took it in time")

	lost := time.Now()
	require.NoError(t, again.Close())
	require.Eventually(t, func() bool { return left(processes) == 0 }, lease+5*time.Second, 5*time.Millisecond)
	assert.GreaterOrEqual(t, time.Since(lost), lease)
	select {
	case <-run.runner.process.gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the runner stays")
	}
}

func TestRunner_EndsWhereNobodyEverHeldTheLease(t *testing.T) {
	r := newRunner(slog.New(slog.DiscardHandler))
	r.lease = 50 * time.Millisecond
	ended := make(chan error, 1)
	go func() { ended <- r.serve(t.Context(), shortDir(t)) }()
	select {
	case err := <-ended:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the runner stays")
	}
}

// tunnel opens a tunnel to address through the proxy of the workspace, and answers what sends a line
// through it and reads it back.
func tunnel(t *testing.T, cfg Config, name v1alpha1.Name, address netip.AddrPort) (status int, echo func(string) (string, error)) {
	t.Helper()
	conn, err := net.Dial("unix", filepath.Join(cfg.egressDir(name), egressSocketName))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", address, address)
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	res, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	require.NoError(t, err)

	return res.StatusCode, func(line string) (string, error) {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := io.WriteString(conn, line+"\n"); err != nil {
			return "", err
		}
		return reader.ReadString('\n')
	}
}

// echoesOn sends back all it is sent, on a port of addr, for as long as a connection is open.
func echoesOn(t *testing.T, addr netip.Addr) netip.AddrPort {
	t.Helper()
	listener, err := net.Listen("tcp", netip.AddrPortFrom(addr, 0).String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()

	return netip.MustParseAddrPort(listener.Addr().String())
}

func TestRunner_NarrowerRulesCloseAnOpenConnection(t *testing.T) {
	requireSandbox(t)
	addr := netip.MustParseAddr("127.0.0.1")
	keptEcho, takenEcho, neverEcho := echoesOn(t, addr), echoesOn(t, addr), echoesOn(t, addr)
	rule := func(to ...netip.AddrPort) []v1alpha1.EgressRule {
		r := v1alpha1.EgressRule{Prefix: netip.PrefixFrom(addr, 32), Protocol: v1alpha1.ProtocolTCP}
		for _, one := range to {
			r.Ports = append(r.Ports, v1alpha1.PortRange{First: one.Port(), Last: one.Port()})
		}
		return []v1alpha1.EgressRule{r}
	}
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{Egress: rule(keptEcho, takenEcho)})
	narrow := func(rules runnerEgressRules) {
		t.Helper()
		require.NoError(t, runOf(p, "one").runner.ask(t.Context(), http.MethodPut, runnerEgressPath, nil, rules, nil))
	}
	_, kept := tunnel(t, cfg, "one", keptEcho)
	_, taken := tunnel(t, cfg, "one", takenEcho)
	for _, echo := range []func(string) (string, error){kept, taken} {
		got, err := echo("a")
		require.NoError(t, err)
		require.Equal(t, "a\n", got)
	}

	narrow(runnerEgressRules{Rules: rule(keptEcho, neverEcho)})
	_, err := taken("b")
	require.Error(t, err, "the open connection is closed")
	got, err := kept("b")
	require.NoError(t, err)
	assert.Equal(t, "b\n", got)
	status, _ := tunnel(t, cfg, "one", takenEcho)
	assert.Equal(t, http.StatusForbidden, status)
	status, _ = tunnel(t, cfg, "one", neverEcho)
	assert.Equal(t, http.StatusForbidden, status, "it is no wider than what the workspace started with")

	narrow(runnerEgressRules{})
	_, err = kept("c")
	require.Error(t, err, "no rule lets nothing through")
	status, _ = tunnel(t, cfg, "one", keptEcho)
	assert.Equal(t, http.StatusForbidden, status)
}

func TestRunner_ShowsNoCommandLineTheEnvironment(t *testing.T) {
	requireSandbox(t)
	const value = "value-of-the-spec-4711"
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{Env: map[string]string{"GIVEN": value}})
	_, env := run(t, p, "one", "env")
	require.Contains(t, env, "GIVEN="+value)

	// A shell that names itself so is found, which shows that the look finds what is there.
	_, own := run(t, p, "one", "sh", "-c", "tr '\\0' ' ' </proc/$$/cmdline; : control-of-the-look")
	require.Contains(t, own, "control-of-the-look")
	seen := 0
	for pid := range sandboxProcesses(t, runOf(p, "one")) {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		require.NoError(t, err)
		seen++
		assert.NotContains(t, string(raw), value, "process %d", pid)
	}
	assert.GreaterOrEqual(t, seen, 4)
	_, open := run(t, p, "one", "sh", "-c", "ls -l /proc/[0-9]*/fd")
	require.Contains(t, open, "->")
	assert.NotContains(t, open, "memfd", "no program of the workspace holds the options")
}

func TestRunner_ServesItsOwnAccountAlone(t *testing.T) {
	open := shortDir(t)
	require.NoError(t, os.Chmod(open, 0o755)) //nolint:gosec // the folder under test
	require.ErrorContains(t, newRunner(slog.Default()).serve(t.Context(), open), "its account alone")
	link := filepath.Join(shortDir(t), "link")
	require.NoError(t, os.Symlink(shortDir(t), link))
	require.ErrorContains(t, newRunner(slog.Default()).serve(t.Context(), link), "its account alone")
	require.ErrorContains(t, newRunner(slog.Default()).serve(t.Context(), "/proc/1/fd"), "of its account", "root's")

	// A connection whose account the kernel does not name stands for another's.
	accepts := func(listener net.Listener) chan net.Conn {
		accepted := make(chan net.Conn, 1)
		go func() {
			if conn, err := (ownAccount{Listener: listener, log: slog.New(slog.DiscardHandler)}).Accept(); err == nil {
				accepted <- conn
			}
		}()
		return accepted
	}
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer tcp.Close()
	unnamed := accepts(tcp)
	conn, err := net.Dial("tcp", tcp.Addr().String())
	require.NoError(t, err)
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, err = conn.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	assert.Empty(t, unnamed)

	own, err := net.Listen("unix", filepath.Join(shortDir(t), "s"))
	require.NoError(t, err)
	defer own.Close()
	named := accepts(own)
	conn, err = net.Dial("unix", own.Addr().String())
	require.NoError(t, err)
	defer conn.Close()
	select {
	case taken := <-named:
		_ = taken.Close()
	case <-time.After(5 * time.Second):
		t.Fatal("its own account is refused")
	}
}

func TestConnectRunner_RefusesAnotherProtocol(t *testing.T) {
	dir := shortDir(t)
	listener, err := net.Listen("unix", filepath.Join(dir, runnerSocketName))
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, runnerVersion{Protocol: RunnerProtocol + 1})
	}), ReadHeaderTimeout: time.Second}
	defer server.Close()
	go func() { _ = server.Serve(listener) }()
	_, err = connectRunner(t.Context(), dir, runnerProcess{gone: make(chan struct{})})
	require.ErrorContains(t, err, "speaks protocol 2, not 1")

	gone := make(chan struct{})
	close(gone)
	_, err = connectRunner(t.Context(), shortDir(t), runnerProcess{gone: gone})
	require.ErrorContains(t, err, "ended before it answered")
}

// refusesTheLease is a runner's control socket in dir that answers its version and gives nobody its lease.
func refusesTheLease(t *testing.T, dir string) {
	t.Helper()
	listener, err := net.Listen("unix", filepath.Join(dir, runnerSocketName))
	require.NoError(t, err)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != runnerVersionPath {
			http.Error(w, "no", http.StatusConflict)
			return
		}
		writeJSON(w, runnerVersion{Protocol: RunnerProtocol})
	}), ReadHeaderTimeout: time.Second}
	t.Cleanup(func() { _ = server.Close() })
	go func() { _ = server.Serve(listener) }()
}

func TestConnectRunner_AnswersNoRunnerThatRefusesItsLease(t *testing.T) {
	dir := shortDir(t)
	refusesTheLease(t, dir)
	runner, err := connectRunner(t.Context(), dir, runnerProcess{gone: make(chan struct{})})
	require.ErrorIs(t, err, errRunnerEnds)
	assert.Nil(t, runner)
}

func TestProvider_AWorkspaceWhoseRunnerRefusesItsLeaseHasFailed(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.StartRunner = func(_ context.Context, id string) error {
		refusesTheLease(t, filepath.Join(cfg.RunnersDir, id))
		return nil
	}
	p := newTestProvider(t, cfg)
	_, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseFailed)
}

func TestProvider_LeavesTheFoldersUntilTheRunnerOfBeforeHasEnded(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	kept := filepath.Join(cfg.dir("one"), "scratch", "kept")
	require.NoError(t, os.MkdirAll(filepath.Dir(kept), 0o700))
	require.NoError(t, os.WriteFile(kept, nil, 0o600))
	there := false
	cfg.StartRunner = func(context.Context, string) error {
		_, err := os.Stat(kept)
		there = err == nil
		return errors.New("the unit does not start")
	}
	p := newTestProvider(t, cfg)
	_, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseFailed)
	assert.True(t, there)
	assert.FileExists(t, kept, "a sandbox may still run on it")
}

func TestDigest_AMemberThatHoldsNothingIsNone(t *testing.T) {
	type before struct {
		A string
		B []string
	}
	type inner struct{ X, Y int }
	type after struct {
		A string
		B []string
		C []string
		D map[string]string
		E bool
		F inner
		G *inner
	}
	old := digest(before{A: "a", B: []string{"b"}})
	assert.Equal(t, old, digest(after{A: "a", B: []string{"b"}}))
	assert.Equal(t, old, digest(after{A: "a", B: []string{"b"}, C: []string{}, D: map[string]string{}}))
	for name, changed := range map[string]after{
		"a list":   {A: "a", B: []string{"b"}, C: []string{"c"}},
		"a map":    {A: "a", B: []string{"b"}, D: map[string]string{"d": ""}},
		"a switch": {A: "a", B: []string{"b"}, E: true},
		"a struct": {A: "a", B: []string{"b"}, F: inner{Y: 1}},
		"pointed":  {A: "a", B: []string{"b"}, G: &inner{Y: 1}},
	} {
		assert.NotEqual(t, old, digest(changed), name)
	}
}

// TestDigest_OfAnEarlierVersion holds that a runner of an earlier version is of the same spec and settings to
// this one: a change of the digests ends the task in hand of every Bot as garam-bot is updated.
func TestDigest_OfAnEarlierVersion(t *testing.T) {
	assert.Equal(t, "fc57cd33ac6171cd8d986338139ebe9ef7036ec36e6863db3b92ce90c7c1a9d3", digest(v1alpha1.Spec{
		Resources: v1alpha1.Resources{CPU: 2, MemoryBytes: 1 << 30, DiskBytes: 1 << 31},
		Env:       map[string]string{"A": "a", "B": ""},
		Ports:     []uint16{7700},
		Egress: []v1alpha1.EgressRule{
			{Prefix: netip.MustParsePrefix("93.184.216.34/32"), Protocol: v1alpha1.ProtocolTCP, Ports: []v1alpha1.PortRange{{First: 443, Last: 443}}},
		},
		Labels:       map[string]string{"bot.garam.sh/bot-name": "ada"},
		SocketDirs:   []v1alpha1.SocketDir{{Host: "/run/tools", Path: "/run/bot-tools"}},
		GatewayHosts: []string{"api.anthropic.com:443"},
	}))
	assert.Equal(t, "4688394e7ebf50ad8cd8763e7ab7192d8977de3914496eb8d260879a17bd7aa6", Config{
		ReadOnly: []string{"/opt/tools"}, Env: map[string]string{"LANG": "C.UTF-8"}, PublicNetwork: true,
		Logins: "/state/logins", PersonHome: "/home/ada", Engines: map[string]Engine{"codex": {LoginDir: "/home/ada/.codex"}},
	}.settings())
}

func TestSandbox_KeepsTheHelpersMemoryFromTheWorkspace(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	running(t, p, "one", v1alpha1.Spec{Env: map[string]string{"GIVEN": "value"}})
	// Its own is there to be read, which shows that the look finds what is open to it.
	code, own := run(t, p, "one", "sh", "-c", "tr '\\0' ' ' </proc/$$/environ && ls /proc/$$/fd && : </proc/$$/mem")
	require.Zero(t, code)
	require.Contains(t, own, "GIVEN=value")
	for _, file := range []string{"environ", "mem", "maps", "auxv"} {
		code, _ = run(t, p, "one", "sh", "-c", "head -c 1 /proc/$PPID/"+file)
		assert.NotZero(t, code, file)
	}
	code, _ = run(t, p, "one", "sh", "-c", "ls /proc/$PPID/fd")
	assert.NotZero(t, code)
	code, name := run(t, p, "one", "sh", "-c", "cat /proc/$PPID/stat")
	require.Zero(t, code, "it is the helper that was asked for")
	assert.Contains(t, name, "(")

	// What the helper does goes on: files, and programs that see themselves.
	require.NoError(t, p.WriteFile(t.Context(), "one", "/workspace/file", []byte("text")))
	content, err := p.ReadFile(t.Context(), "one", "/workspace/file")
	require.NoError(t, err)
	assert.Equal(t, "text", string(content))
	code, out := run(t, p, "one", "sh", "-c", "cat /workspace/file; sh -c 'readlink /proc/self/exe >/dev/null && echo child'")
	assert.Zero(t, code)
	assert.Equal(t, "textchild\n", out)
}

func TestRunner_BeginsTheLogAnewWhileTheWorkspaceRuns(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Entrypoint = []string{"sh", "-c", `i=0; while [ $i -lt 9000 ]; do printf '%01023d\n' $i; i=$((i+1)); done; echo last; exec sleep 300`}
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})
	log := filepath.Join(cfg.dir("one"), "log")
	require.Eventually(t, func() bool {
		raw, err := os.ReadFile(log)
		return err == nil && bytes.HasSuffix(raw, []byte("\nlast\n"))
	}, 20*time.Second, 20*time.Millisecond)
	now, err := os.ReadFile(log)
	require.NoError(t, err)
	before, err := os.ReadFile(log + earlierLog)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(now), maxLog)
	assert.LessOrEqual(t, len(before), maxLog)
	assert.Greater(t, len(before), maxLog/2)
	// 9000 lines are two logs and a bit: the first of the three is gone, and nothing between the others is.
	lines := bytes.Split(bytes.TrimSuffix(append(before, now...), []byte("\nlast\n")), []byte("\n"))
	assert.Equal(t, fmt.Sprintf("%01023d", 8999), string(lines[len(lines)-1]))
	for i := 2; i < len(lines); i++ {
		a, _ := strconv.Atoi(string(lines[i-1]))
		b, _ := strconv.Atoi(string(lines[i]))
		require.Equal(t, a+1, b)
	}
	matches, err := filepath.Glob(log + "*")
	require.NoError(t, err)
	assert.Len(t, matches, 2)
}

// TestSandbox_ReachesNothingOfGaramsOwnFolders holds that a workspace writes, reads and lists none of the
// folders an update depends on, whether or not a spec asks for one, and reads the adapter it runs, alone of
// the version that has it (garam ADR-0395).
func TestSandbox_ReachesNothingOfGaramsOwnFolders(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	root := outsideTmp(t)
	cfg.StateDir, cfg.RuntimeDir, cfg.RunnersDir = filepath.Join(root, "state"), filepath.Join(root, "run"), filepath.Join(root, "runners")
	versions, launcher, gateways := filepath.Join(root, "garam", "versions"), filepath.Join(root, "garam", "launcher"), filepath.Join(root, "egress")
	cfg.Hidden = []string{versions, launcher, gateways}
	writeFiles(t, versions, map[string]string{"1.0/garam-desktop": "app", ".partial/2.0": "half"})
	writeFiles(t, launcher, map[string]string{"state.json": "{}", "copies/1.0/garam.db": "data"})
	writeFiles(t, gateways, map[string]string{"1/sock/control": ""})
	adapter := filepath.Join(versions, "1.0", "claude-adapter")
	program, err := os.ReadFile(cfg.Entrypoint[0])
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(adapter, program, 0o500)) //nolint:gosec // it is run
	cfg.Entrypoint = []string{adapter}
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})

	folders := map[string]string{ // each with a file in it
		cfg.RunnersDir:                          filepath.Join(filepath.Base(cfg.runnerDir("one")), runnerGuestName),
		cfg.runnerDir("one"):                    runnerSocketName,
		cfg.StateDir:                            cfg.Place + "/one/" + recordFile,
		versions:                                "1.0/claude-adapter",
		filepath.Join(versions, "1.0"):          "garam-desktop",
		filepath.Join(versions, ".partial"):     "2.0",
		launcher:                                "state.json",
		filepath.Join(launcher, "copies/1.0"):   "garam.db",
		gateways:                                "1/sock/control",
		filepath.Join(gateways, "1", "sock"):    "control",
		filepath.Dir(versions):                  "launcher/state.json",
		filepath.Dir(guestHelperPath) + "/none": "", // control: a path that is nowhere is refused too
	}
	for folder, file := range folders {
		file = filepath.Join(folder, file)
		if !strings.HasPrefix(folder, "/.garam") {
			_, err := os.Lstat(file)
			require.NoError(t, err, "the host has it")
			spec := v1alpha1.Spec{Resources: resources, SocketDirs: []v1alpha1.SocketDir{{Host: folder, Path: "/run/garam-tools"}}}
			_, _, err = p.Create(t.Context(), "asks", spec)
			require.ErrorIs(t, err, v1alpha1.ErrInvalid, folder)
		}
		for what, argv := range map[string][]string{
			"list":    {"ls", folder},
			"read":    {"cat", file},
			"write":   {"sh", "-c", "echo planted > " + filepath.Join(folder, "planted")},
			"replace": {"sh", "-c", "echo planted > " + file},
			"connect": {guestHelperPath, "unix-connect", file},
		} {
			code, out := run(t, p, "one", argv...)
			assert.NotZero(t, code, "%s %s: %s", what, folder, out)
		}
	}
	var size int
	code, out := run(t, p, "one", "sh", "-c", "wc -c < "+adapterPath)
	require.Zero(t, code, out)
	_, err = fmt.Sscan(out, &size)
	require.NoError(t, err)
	assert.Len(t, program, size, "it reads its own adapter")
	for _, argv := range [][]string{
		{"sh", "-c", "echo planted > " + adapterPath}, {"rm", "-f", adapterPath}, {"chmod", "700", adapterPath},
		{"sh", "-c", "echo planted > " + filepath.Dir(adapterPath) + "/planted"},
	} {
		code, out := run(t, p, "one", argv...)
		assert.NotZero(t, code, "%q: %s", argv, out)
	}
	after, err := os.ReadFile(adapter)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(program, after))
}

// TestSandbox_ShowsTheAdapterWhereItIsAlreadyShownAtItsOwnPath holds that the mount of its own is for an
// adapter no other mount shows.
func TestSandbox_ShowsTheAdapterWhereItIsAlreadyShownAtItsOwnPath(t *testing.T) {
	p := &Provider{cfg: Config{ReadOnly: []string{"/srv/tools"}}}
	for file, want := range map[string]string{
		"/usr/lib/garam-bot/claude-adapter": "/usr/lib/garam-bot/claude-adapter",
		"/srv/tools/claude-adapter":         "/srv/tools/claude-adapter",
		"claude-adapter":                    "claude-adapter",
		"/home/sam/versions/claude-adapter": adapterPath,
	} {
		s := sandboxSpec{argv: []string{file, "codex"}}
		p.adapterMount(&s)
		assert.Equal(t, []string{want, "codex"}, s.argv)
		if want == adapterPath {
			assert.Equal(t, []string{"--ro-bind", file, adapterPath}, s.binds)
		} else {
			assert.Empty(t, s.binds)
		}
	}
}

func TestBubblewrap_LeavesNothingOfTheOptionsInTheCommandLine(t *testing.T) {
	b := bubblewrap{path: "/usr/bin/bwrap", helper: "/usr/bin/garam-bot", helperArgs: []string{"sandbox-guest"}}
	s := sandboxSpec{home: "/h", workdir: "/w", stage: []string{"serve"}, argv: []string{"adapter"}, env: []map[string]string{{"KEY": "value"}}}
	argv, options := b.unseen(s, guest.ListenFD+1)
	assert.Contains(t, options, "value")
	assert.NotContains(t, argv, "value")
	whole := b.args(s)
	assert.Len(t, whole, len(argv)-2+len(options), "--args and its descriptor stand for the options")
	assert.Subset(t, whole, options)
}

// TestRunner_WaitsForItsCaller holds that a runner whose sandbox ended stays until someone was told why.
func TestRunner_WaitsForItsCaller(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Entrypoint = []string{"sh", "-c", "exit 7"}
	p := newTestProvider(t, cfg)
	_, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources})
	require.NoError(t, err)
	waitPhase(t, p, "one", v1alpha1.PhaseFailed)
	ws, err := p.Get(t.Context(), "one")
	require.NoError(t, err)
	assert.Contains(t, ws.Status.Reason, "exit status 7")
	select {
	case <-runOf(p, "one").runner.process.gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the runner stays once its caller was told")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	assert.Error(t, runOf(p, "one").runner.stop(ctx, 0))
}

// renews has the workspace's engine renew its login for within, as the runner sees it.
func renews(t *testing.T, r *runner, within time.Duration) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	require.NotNil(t, r.run)
	renewing{in: &r.run.renewals, file: filepath.Join(t.TempDir(), "login"), within: within}.begin()
}

func TestRunner_WaitsForARenewalBeforeItEndsByItself(t *testing.T) {
	const lease, within = 200 * time.Millisecond, 2 * time.Second
	for name, end := range map[string]func(run *process, told context.CancelFunc){
		"nobody holds the lease": func(run *process, _ context.CancelFunc) { run.runner.close() },
		"it is told to end":      func(_ *process, told context.CancelFunc) { told() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			requireSandbox(t)
			p := newTestProvider(t, testConfig(t))
			var own *runner
			ctx, told := context.WithCancel(t.Context())
			defer told()
			p.spawn = func(_ []string, dir string) (runnerProcess, error) {
				own = newRunner(p.log)
				own.lease = lease
				gone := make(chan struct{})
				go func() {
					defer close(gone)
					_ = own.serve(ctx, dir)
				}()
				return runnerProcess{gone: gone, kill: told}, nil
			}
			running(t, p, "one", v1alpha1.Spec{})
			processes := sandboxProcesses(t, runOf(p, "one"))
			renews(t, own, within)
			began := time.Now()
			end(runOf(p, "one"), told)
			time.Sleep(within / 2)
			require.NotZero(t, left(processes), "the engine renews its login")
			require.Eventually(t, func() bool { return left(processes) == 0 }, within+3*time.Second, 5*time.Millisecond)
			assert.GreaterOrEqual(t, time.Since(began), within)
		})
	}
}

func TestRunner_GoesOnForOneThatTakesTheLeaseAsItRunsOut(t *testing.T) {
	requireSandbox(t)
	const lease = 200 * time.Millisecond
	p := newTestProvider(t, testConfig(t))
	var own *runner
	inProcess(p, func(r *runner) { r.lease, own = lease, r })
	running(t, p, "one", v1alpha1.Spec{})
	run := runOf(p, "one")
	processes := sandboxProcesses(t, run)
	// The renewal holds the runner between the end of the lease and its own.
	renews(t, own, 5*lease)
	run.runner.close()
	time.Sleep(3 * lease)
	again, err := takeLease(t.Context(), run.runner.calls.socket)
	require.NoError(t, err)
	time.Sleep(5 * lease)
	require.NotZero(t, left(processes), "the new holder came before the end")

	lost := time.Now()
	require.NoError(t, again.Close())
	require.Eventually(t, func() bool {
		own.mu.Lock()
		defer own.mu.Unlock()
		return own.holders == 0
	}, 5*time.Second, time.Millisecond)
	own.expired <- struct{}{} // what the timer of a lease before said
	require.Eventually(t, func() bool {
		own.mu.Lock()
		defer own.mu.Unlock()
		return own.ending
	}, 5*time.Second, time.Millisecond)
	assert.GreaterOrEqual(t, time.Since(lost), lease, "a lease that ran out before is not this one's")
	_, err = takeLease(t.Context(), run.runner.calls.socket)
	require.ErrorIs(t, err, errRunnerEnds, "one that ends gives no lease")
	require.Eventually(t, func() bool { return left(processes) == 0 }, 5*time.Second, 5*time.Millisecond)
}

func TestRunner_ToldToEndLetsTheWorkspaceEndItsWork(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Entrypoint = []string{"sh", "-c", "trap 'sleep 0.3; echo done > /workspace/ended; exit 0' TERM; : > /workspace/ready; while :; do sleep 0.05; done"}
	p := newTestProvider(t, cfg)
	running(t, p, "one", v1alpha1.Spec{})
	run := runOf(p, "one")
	var state runnerState
	require.NoError(t, run.runner.ask(t.Context(), http.MethodGet, runnerStatePath, nil, nil, &state))
	runner, _, ok := statOf(state.PID)
	require.True(t, ok)
	require.NotEqual(t, os.Getpid(), runner)
	// The workspace runs before its shell has set the trap, and a signal until then ends the shell.
	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(cfg.dir("one"), "data", "ready"))
		return err == nil
	}, 10*time.Second, 5*time.Millisecond)
	require.NoError(t, syscall.Kill(runner, syscall.SIGTERM))
	select {
	case <-run.done:
	case <-time.After(10 * time.Second):
		t.Fatal("it stays")
	}
	assert.FileExists(t, filepath.Join(cfg.dir("one"), "data", "ended"))
}

// TestSandboxRun_SignalsNoProcessAfterItsOwn has the number of a sandbox that ended be another's.
func TestSandboxRun_SignalsNoProcessAfterItsOwn(t *testing.T) {
	start := func(args ...string) *exec.Cmd {
		cmd := exec.Command(args[0], args[1:]...) //nolint:gosec // the test's own
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
		require.NoError(t, cmd.Start())
		return cmd
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ended := start("true")
	run := &sandboxRun{pid: ended.Process.Pid}
	run.awaitDeath()
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", ended.Process.Pid))
	require.NoError(t, err, "nothing waited for it, so its number is no other's yet")
	assert.Contains(t, string(raw), ") Z ")
	require.NoError(t, ended.Wait())

	other := start("sleep", "60")
	run.pid = other.Process.Pid
	run.kill()
	time.Sleep(50 * time.Millisecond)
	_, _, lives := statOf(other.Process.Pid)
	assert.True(t, lives)
	run.dead = false // the control
	run.kill()
	require.ErrorContains(t, other.Wait(), "killed")
}

func TestSealedOptions_RefuseANUL(t *testing.T) {
	_, err := sealedOptions([]string{"--setenv", "A", "a\x00--ro-bind\x00/etc\x00/planted"})
	require.ErrorContains(t, err, "NUL")
	file, err := sealedOptions([]string{"--setenv", "A", "\xff"})
	require.NoError(t, err)
	raw, err := io.ReadAll(file)
	require.NoError(t, err)
	assert.Equal(t, "--setenv\x00A\x00\xff\x00", string(raw))
	require.NoError(t, file.Close())
}

func TestCreate_StartsNothingOnAnEnvironmentThatHoldsANUL(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	_, _, err := p.Create(t.Context(), "one", v1alpha1.Spec{Resources: resources, Env: map[string]string{"A": "a\x00--ro-bind\x00/etc\x00/planted"}})
	require.NoError(t, err)
	ws, err := p.Get(t.Context(), "one")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseFailed, ws.Status.Phase)
	assert.Contains(t, ws.Status.Reason, "NUL")
}

func TestRunnerLaunch_CarriesEveryByteOfAPath(t *testing.T) {
	const odd = "/srv/\xff\xfe한 \"x\""
	launch := runnerLaunch{
		Argv: hostTexts{odd, ""}, Options: hostTexts{odd}, Guest: odd, Log: odd, Placeholders: hostTexts{odd},
		PlaceholdersFile: odd, LoginLock: odd, Egress: &runnerEgress{Dir: odd, LoginFile: odd, GatewayDir: odd},
	}
	raw, err := json.Marshal(launch)
	require.NoError(t, err)
	var read runnerLaunch
	require.NoError(t, json.Unmarshal(raw, &read))
	assert.Equal(t, launch, read)
}

func TestRotatedLog_StaysWithinItsSizeWhereItCannotBeKept(t *testing.T) {
	var warned bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&warned, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	path := filepath.Join(t.TempDir(), "log")
	// The name of the log before is a folder's that holds a file, so nothing is renamed there.
	writeFiles(t, path+earlierLog, map[string]string{"held": ""})
	log, err := openLog(path)
	require.NoError(t, err)
	line := append(bytes.Repeat([]byte("x"), maxLog/4), '\n')
	for i := range 40 {
		line[0] = byte('0' + i%10)
		n, err := log.Write(line)
		require.NoError(t, err)
		require.Equal(t, len(line), n)
	}
	_, err = log.Write([]byte("the last\n"))
	require.NoError(t, err)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(raw), maxLog)
	assert.True(t, bytes.HasSuffix(raw, append(bytes.Clone(line), "the last\n"...)), "it goes on")
	assert.Equal(t, 1, strings.Count(warned.String(), "begun anew"), warned.String())
	require.NoError(t, log.Close())

	// Neither kept nor emptied: what does not fit is left out.
	warned.Reset()
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("y"), maxLog), 0o600))
	require.NoError(t, os.Chmod(path, 0o200))
	log, err = openLog(path)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(path, 0o000))
	for range 3 {
		_, err = log.Write(line)
		require.NoError(t, err)
	}
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, int64(maxLog), info.Size())
	assert.Equal(t, 1, strings.Count(warned.String(), "begun anew"), warned.String())
}

// TestProvider_AnswersOfTheOthersWhileARunnerStandsStill holds too that such a run is stopped.
func TestProvider_AnswersOfTheOthersWhileARunnerStandsStill(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	running(t, p, "one", v1alpha1.Spec{})
	asked, gone := make(chan struct{}), make(chan struct{})
	spawn := p.spawn
	p.spawn = func(_ []string, dir string) (runnerProcess, error) {
		listener, err := net.Listen("unix", filepath.Join(dir, runnerSocketName))
		if err != nil {
			return runnerProcess{}, err
		}
		server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			switch req.URL.Path {
			case runnerVersionPath:
				writeJSON(w, runnerVersion{Protocol: RunnerProtocol})
			case runnerLeasePath:
				w.WriteHeader(http.StatusOK)
			case runnerStartPath:
				close(asked)
				<-gone
			default:
				<-gone
			}
		})}
		go func() { _ = server.Serve(listener) }()
		var once sync.Once
		return runnerProcess{gone: gone, kill: func() { once.Do(func() { close(gone); _ = server.Close() }) }}, nil
	}
	created := make(chan error, 1)
	go func() {
		_, _, err := p.Create(context.Background(), "still", v1alpha1.Spec{Resources: resources})
		created <- err
	}()
	<-asked
	p.spawn = spawn

	began := time.Now()
	ws, err := p.Get(t.Context(), "one")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhaseRunning, ws.Status.Phase)
	all, err := p.List(t.Context())
	require.NoError(t, err)
	assert.Len(t, all, 2)
	code, _ := run(t, p, "one", "true")
	assert.Zero(t, code)
	ws, err = p.Get(t.Context(), "still")
	require.NoError(t, err)
	assert.Equal(t, v1alpha1.PhasePending, ws.Status.Phase)
	require.NoError(t, p.StopAccount(t.Context(), ClaudeHarness, "", 0), "every workspace of no account, that one among them")
	assert.Less(t, time.Since(began), runnerStarts/2)
	require.NoError(t, <-created)
	waitPhase(t, p, "still", v1alpha1.PhaseStopped)
}
