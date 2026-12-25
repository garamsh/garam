package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	go func() { ended <- r.serve(shortDir(t)) }()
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
	require.ErrorContains(t, newRunner(slog.Default()).serve(open), "its account alone")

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
	cfg.StateDir, cfg.RuntimeDir = filepath.Join(root, "state"), filepath.Join(root, "run")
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
		cfg.RuntimeDir:                          filepath.Base(cfg.controlSocket("one")),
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
