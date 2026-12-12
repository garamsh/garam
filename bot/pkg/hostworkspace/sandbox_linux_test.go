package hostworkspace

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// running creates a workspace of spec and waits until it runs.
func running(t *testing.T, p *Provider, name v1alpha1.Name, spec v1alpha1.Spec) {
	t.Helper()
	if spec.Resources == (v1alpha1.Resources{}) {
		spec.Resources = resources
	}
	if _, _, err := p.Create(t.Context(), name, spec); err != nil {
		t.Fatalf("Create %s: %v", name, err)
	}
	t.Cleanup(func() { _ = p.Delete(t.Context(), name) })
	waitPhase(t, p, name, v1alpha1.PhaseRunning)
}

func waitPhase(t *testing.T, p *Provider, name v1alpha1.Name, want v1alpha1.Phase) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		ws, err := p.Get(t.Context(), name)
		if err == nil && ws.Status.Phase == want {
			return
		}
		if time.Now().After(deadline) {
			log, _ := os.ReadFile(filepath.Join(p.cfg.dir(name), "log"))
			t.Fatalf("%s is not %s: %+v, %v; its log:\n%s", name, want, ws.Status, err, log)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// run runs argv in the workspace and answers its exit code and its output.
func run(t *testing.T, p *Provider, name v1alpha1.Name, argv ...string) (int32, string) {
	t.Helper()
	res, err := p.Exec(t.Context(), name, v1alpha1.ExecRequest{Command: argv, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatalf("Exec %q: %v", argv, err)
	}

	return res.ExitCode, string(res.Stdout) + string(res.Stderr)
}

// The places a workspace may write, and places outside them that its mounts alone leave writable:
// the sandbox's own root and the helper's folder, which Landlock refuses.
var (
	writable   = []string{v1alpha1.DataPath + "/w", "/tmp/w", "/run/w"}
	outsideFSs = []string{"/escape", "/.garam/escape"}
)

// TestSandbox_WritesOnlyUnderItsOwnFolders holds that a workspace writes under its folder, /tmp and
// /run alone, and that Landlock is what refuses the rest: without it, the same writes go through.
func TestSandbox_WritesOnlyUnderItsOwnFolders(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	running(t, p, "confined", v1alpha1.Spec{})
	for _, path := range writable {
		if code, out := run(t, p, "confined", "sh", "-c", "echo x > "+path); code != 0 {
			t.Errorf("write %s: exit %d: %s", path, code, out)
		}
	}
	for _, path := range append(slicesOf(outsideFSs), "/etc/escape", "/usr/escape") {
		if code, _ := run(t, p, "confined", "sh", "-c", "echo x > "+path); code == 0 {
			t.Errorf("write %s: exit 0, want a refusal", path)
		}
	}

	open := newTestProvider(t, testConfig(t))
	open.noLandlock = true
	running(t, open, "unconfined", v1alpha1.Spec{})
	for _, path := range outsideFSs {
		if code, out := run(t, open, "unconfined", "sh", "-c", "echo x > "+path); code != 0 {
			t.Errorf("without Landlock, write %s: exit %d, want 0, so that Landlock is what refuses it: %s", path, code, out)
		}
	}
}

func slicesOf(s []string) []string { return append([]string(nil), s...) }

// TestSandbox_HidesTheHostsSession holds that none of the host's agent socket, session bus or display
// reaches a workspace, by name or by path, nor an abstract socket of the host, nor the host's home or
// the provider's own folders (ADR 0220).
func TestSandbox_HidesTheHostsSession(t *testing.T) {
	requireSandbox(t)
	dir := shortDir(t)
	agent := filepath.Join(dir, "agent.sock")
	listener, err := net.Listen("unix", agent)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	abstract := fmt.Sprintf("@hostworkspace-test-%d", os.Getpid())
	abstractListener, err := net.Listen("unix", abstract)
	if err != nil {
		t.Fatal(err)
	}
	defer abstractListener.Close()
	t.Setenv("SSH_AUTH_SOCK", agent)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+agent)
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")

	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "hidden", v1alpha1.Spec{})

	_, env := run(t, p, "hidden", "env")
	for _, name := range []string{"SSH_AUTH_SOCK", "DBUS_SESSION_BUS_ADDRESS", "DISPLAY", "WAYLAND_DISPLAY"} {
		if strings.Contains(env, name+"=") {
			t.Errorf("the workspace's environment names %s:\n%s", name, env)
		}
	}
	hidden := []string{agent, cfg.StateDir, cfg.RuntimeDir, "/var"}
	if home, err := os.UserHomeDir(); err == nil && !strings.HasPrefix(home, "/usr/") && !strings.HasPrefix(home, "/etc/") {
		hidden = append(hidden, home)
	}
	for _, path := range hidden {
		if code, _ := run(t, p, "hidden", "test", "-e", path); code == 0 {
			t.Errorf("the workspace sees the host's %s", path)
		}
	}
	for _, address := range []string{abstract, agent} {
		if code, _ := run(t, p, "hidden", guestHelperPath, "unix-connect", address); code == 0 {
			t.Errorf("the workspace connected to the host's socket %s", address)
		}
	}
}

// hostAddr is an address of the host's that is not loopback, which a workspace reaches through the
// proxy alone, or the test is skipped.
func hostAddr(t *testing.T) netip.Addr {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		prefix, err := netip.ParsePrefix(a.String())
		if err == nil && prefix.Addr().Is4() && !prefix.Addr().IsLoopback() && !prefix.Addr().IsLinkLocalUnicast() {
			return prefix.Addr()
		}
	}
	t.Skip("the host has no address but loopback")

	return netip.Addr{}
}

// echoListener echoes each line on a port of addr and answers its address.
func echoListener(t *testing.T, addr netip.Addr) netip.AddrPort {
	t.Helper()
	listener, err := net.Listen("tcp", netip.AddrPortFrom(addr, 0).String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				line, err := bufio.NewReader(conn).ReadString('\n')
				if err == nil {
					_, _ = conn.Write([]byte(line))
				}
			}()
		}
	}()

	return netip.MustParseAddrPort(listener.Addr().String())
}

// httpListener answers 200 to every request on a port of addr.
func httpListener(t *testing.T, addr netip.Addr) netip.AddrPort {
	t.Helper()
	listener, err := net.Listen("tcp", netip.AddrPortFrom(addr, 0).String())
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}), ReadHeaderTimeout: time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	return netip.MustParseAddrPort(listener.Addr().String())
}

// TestSandbox_SendsOutOnlyWhatItsRulesAllow holds NET-1 through the proxy: a tunnel and a plain HTTP
// request reach a port a rule names, the proxy refuses another port of the same host, and nothing
// leaves the workspace except through the proxy.
func TestSandbox_SendsOutOnlyWhatItsRulesAllow(t *testing.T) {
	requireSandbox(t)
	addr := hostAddr(t)
	allowed, other := echoListener(t, addr), echoListener(t, addr)
	web, otherWeb := httpListener(t, addr), httpListener(t, addr)
	p := newTestProvider(t, testConfig(t))
	rule := v1alpha1.EgressRule{
		Prefix:   netip.PrefixFrom(addr, addr.BitLen()),
		Protocol: v1alpha1.ProtocolTCP,
		Ports:    []v1alpha1.PortRange{{First: allowed.Port(), Last: allowed.Port()}, {First: web.Port(), Last: web.Port()}},
	}
	running(t, p, "egress", v1alpha1.Spec{Egress: []v1alpha1.EgressRule{rule}})

	cases := []struct {
		argv []string
		want int32
	}{
		{[]string{guestHelperPath, "egress-connect", allowed.String()}, 0},
		{[]string{guestHelperPath, "egress-connect", other.String()}, exitRefused},
		{[]string{guestHelperPath, "egress-get", "http://" + web.String() + "/"}, 0},
		{[]string{guestHelperPath, "egress-get", "http://" + otherWeb.String() + "/"}, exitRefused},
		{[]string{guestHelperPath, "egress-connect", "127.0.0.1:" + fmt.Sprint(web.Port())}, exitRefused},
		// Straight out, not through the proxy, the workspace has no route.
		{[]string{"connect", allowed.String()}, 1},
	}
	for _, c := range cases {
		if code, out := run(t, p, "egress", c.argv...); code != c.want {
			t.Errorf("%q: exit %d, want %d: %s", c.argv, code, c.want, out)
		}
	}

	// A workspace with no rule and no public network has no proxy at all.
	running(t, p, "closed", v1alpha1.Spec{})
	if code, out := run(t, p, "closed", guestHelperPath, "egress-connect", allowed.String()); code == 0 {
		t.Errorf("a workspace with no rule reached %s: %s", allowed, out)
	}
}

// TestNew_StartsAgainTheWorkspacesThatWereRunning holds that a provider made anew, as after the
// daemon's restart, runs again each workspace recorded as running, with its folder, and leaves a
// stopped one stopped.
func TestNew_StartsAgainTheWorkspacesThatWereRunning(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	first := newTestProvider(t, cfg)
	running(t, first, "kept", v1alpha1.Spec{})
	running(t, first, "stopped", v1alpha1.Spec{})
	want := []byte("kept\n")
	if err := first.WriteFile(t.Context(), "kept", v1alpha1.DataPath+"/f", want); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Stop(t.Context(), "stopped", time.Second); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, first, "stopped", v1alpha1.PhaseStopped)
	_ = first.Close()

	second := newTestProvider(t, cfg)
	waitPhase(t, second, "kept", v1alpha1.PhaseRunning)
	got, err := second.ReadFile(t.Context(), "kept", v1alpha1.DataPath+"/f")
	if err != nil || string(got) != string(want) {
		t.Fatalf("ReadFile after the restart: %q, %v", got, err)
	}
	waitPhase(t, second, "stopped", v1alpha1.PhaseStopped)
}

// TestUnsandboxed_RunsOnTheHostAsItIs holds developer mode: the workspace sees the host's files, its
// own folder is still at DataPath, it reaches any destination through its proxy, and it takes no
// egress rule, which it does not enforce.
func TestUnsandboxed_RunsOnTheHostAsItIs(t *testing.T) {
	requireSandbox(t)
	addr := hostAddr(t)
	echo := echoListener(t, addr)
	cfg := testConfig(t)
	cfg.Unsandboxed = true
	p := newTestProvider(t, cfg)
	caps, _ := p.Capabilities(t.Context())
	if caps.Egress || caps.PublicNetwork {
		t.Fatalf("developer mode reports %+v", caps)
	}
	_, _, err := p.Create(t.Context(), "rules", v1alpha1.Spec{Resources: resources, Egress: []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("192.0.2.0/24"), Protocol: v1alpha1.ProtocolTCP}}})
	if !errorsIs(err, v1alpha1.ErrUnsupported) {
		t.Fatalf("Create with a rule in developer mode: %v, want ErrUnsupported", err)
	}
	running(t, p, "dev", v1alpha1.Spec{Ports: []uint16{7}})
	running(t, p, "dev2", v1alpha1.Spec{Ports: []uint16{7}})
	// /var is no system path a sandbox shows, and not one developer mode lays its own over.
	if _, err := os.Stat("/var"); err == nil {
		if code, out := run(t, p, "dev", "test", "-d", "/var"); code != 0 {
			t.Errorf("developer mode hides the host's /var: %s", out)
		}
	}
	if code, out := run(t, p, "dev", guestHelperPath, "egress-connect", echo.String()); code != 0 {
		t.Errorf("developer mode does not reach %s: exit %d: %s", echo, code, out)
	}
	if err := p.WriteFile(t.Context(), "dev", v1alpha1.DataPath+"/f", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg.dir("dev"), "data", "f")); err != nil {
		t.Errorf("the workspace's file is not in its folder: %v", err)
	}
}

// TestSandbox_SocketDirIsReachedReadOnly holds SOCK-1 for the host sandbox: the workspace connects to
// a socket of its socket directory, also when its caller makes it again, and writes, removes and
// binds nothing there.
func TestSandbox_SocketDirIsReachedReadOnly(t *testing.T) {
	requireSandbox(t)
	dir := shortDir(t)
	socket := filepath.Join(dir, "tool.sock")
	listen := func() net.Listener {
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = listener.Close() })
		return listener
	}
	first := listen()
	p := newTestProvider(t, testConfig(t))
	const path = "/run/garam-tools"
	running(t, p, "sockets", v1alpha1.Spec{SocketDirs: []v1alpha1.SocketDir{{Host: dir, Path: path}}})

	if code, out := run(t, p, "sockets", guestHelperPath, "unix-connect", path+"/tool.sock"); code != 0 {
		t.Fatalf("connect to the socket directory's socket: exit %d: %s", code, out)
	}
	_ = first.Close()
	listen()
	if code, out := run(t, p, "sockets", guestHelperPath, "unix-connect", path+"/tool.sock"); code != 0 {
		t.Fatalf("connect to the socket made again: exit %d: %s", code, out)
	}
	for _, argv := range [][]string{
		{"sh", "-c", "echo x > " + path + "/planted"},
		{"rm", "-f", path + "/tool.sock"},
		{"mv", path + "/tool.sock", path + "/moved.sock"},
	} {
		if code, _ := run(t, p, "sockets", argv...); code == 0 {
			t.Errorf("%q in the socket directory: exit 0, want a refusal", argv)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "tool.sock" {
		t.Fatalf("the host's socket directory holds %v, %v; want tool.sock alone", entries, err)
	}
}

// TestSandbox_BoundedRead holds READ-1 for the host sandbox: a link the
// workspace plants at the file or at a directory of its path is refused, and a file past the limit
// is refused with nothing of it returned.
func TestSandbox_BoundedRead(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	running(t, p, "bounded", v1alpha1.Spec{})
	dir := v1alpha1.DataPath
	if err := p.WriteFile(t.Context(), "bounded", dir+"/real/secret", []byte("ten bytes!")); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, p, "bounded", "ln", "-s", dir+"/real", dir+"/memory"); code != 0 {
		t.Fatalf("plant a directory link: exit %d: %s", code, out)
	}
	if code, out := run(t, p, "bounded", "ln", "-s", dir+"/real/secret", dir+"/MEMORY.md"); code != 0 {
		t.Fatalf("plant a file link: exit %d: %s", code, out)
	}

	got, err := p.ReadFileBounded(t.Context(), "bounded", dir+"/real/secret", 10)
	if err != nil || string(got) != "ten bytes!" {
		t.Fatalf("a file at its limit: %q, %v", got, err)
	}
	for _, path := range []string{dir + "/MEMORY.md", dir + "/memory/secret"} {
		if got, err := p.ReadFileBounded(t.Context(), "bounded", path, 10); !errors.Is(err, v1alpha1.ErrInvalid) || len(got) != 0 {
			t.Errorf("a read through a link at %s: %q, %v, want ErrInvalid", path, got, err)
		}
	}
	if _, err := p.ReadFileBounded(t.Context(), "bounded", dir+"/real/secret", 9); !errors.Is(err, v1alpha1.ErrFileTooLarge) {
		t.Errorf("a file past its limit: %v, want ErrFileTooLarge", err)
	}
	if _, err := p.ReadFileBounded(t.Context(), "bounded", dir+"/absent", 9); !errors.Is(err, v1alpha1.ErrFileNotFound) {
		t.Errorf("a missing file: %v, want ErrFileNotFound", err)
	}
}

// TestSandbox_ReachesNoOtherWorkspacesFolderByPath holds that a workspace cannot open another
// workspace's data by the host path it lies at, nor list the state folder that holds both, and sees
// its own data at DataPath alone (ADR-0252).
func TestSandbox_ReachesNoOtherWorkspacesFolderByPath(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "alpha", v1alpha1.Spec{})
	running(t, p, "beta", v1alpha1.Spec{})
	if code, out := run(t, p, "beta", "sh", "-c", "echo secret > "+v1alpha1.DataPath+"/own"); code != 0 {
		t.Fatalf("beta writes its own data: exit %d: %s", code, out)
	}
	betaData := filepath.Join(cfg.dir("beta"), "data")
	for _, argv := range [][]string{
		{"cat", filepath.Join(betaData, "own")},
		{"ls", betaData},
		{"ls", cfg.StateDir},
		{"ls", cfg.placeDir()},
		{"ls", cfg.RuntimeDir},
	} {
		if code, out := run(t, p, "alpha", argv...); code == 0 {
			t.Errorf("alpha ran %q: exit 0, want a refusal; it printed %q", argv, out)
		}
	}
	if code, out := run(t, p, "alpha", "ls", v1alpha1.DataPath+"/own"); code == 0 {
		t.Errorf("alpha lists beta's file at its own DataPath: %s", out)
	}
}

// TestNew_RefusesAReadOnlyPathThatShowsOtherBotsFolders holds that an operator cannot bind the state,
// the runtime or the accounts folder, or a folder holding or inside one, into every workspace.
func TestNew_RefusesAReadOnlyPathThatShowsOtherBotsFolders(t *testing.T) {
	requireSandbox(t)
	base := testConfig(t)
	base.ClaudeAccounts = filepath.Join(filepath.Dir(base.StateDir), "accounts")
	for name, path := range map[string]string{
		"the state folder":        base.StateDir,
		"inside the state folder": filepath.Join(base.StateDir, base.Place, "alpha"),
		"holding the state":       filepath.Dir(base.StateDir),
		"the runtime folder":      base.RuntimeDir,
		"the accounts folder":     base.ClaudeAccounts,
	} {
		cfg := base
		cfg.ReadOnly = []string{path}
		if p, err := New(cfg); err == nil {
			_ = p.Close()
			t.Errorf("%s as a read-only path: no refusal", name)
		}
	}
}

// TestCreate_RefusesASocketDirectoryOfOtherBotsFolders holds that a spec cannot bind the state folder
// as a socket directory.
func TestCreate_RefusesASocketDirectoryOfOtherBotsFolders(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	for _, host := range []string{cfg.StateDir, cfg.dir("beta"), cfg.RuntimeDir} {
		spec := v1alpha1.Spec{Resources: resources, SocketDirs: []v1alpha1.SocketDir{{Host: host, Path: "/run/garam-tools"}}}
		if _, _, err := p.Create(t.Context(), "alpha", spec); !errors.Is(err, v1alpha1.ErrInvalid) {
			t.Errorf("Create with socket directory %s: %v, want ErrInvalid", host, err)
		}
	}
}
