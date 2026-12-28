package hostworkspace

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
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

// An adapter leaves an engine's own sandbox off where this variable says
// so, so no spec may say it of a workspace that is not confined.
func TestSandbox_SaysItIsFencedOnlyWhereItIsConfined(t *testing.T) {
	requireSandbox(t)
	claimed := v1alpha1.Spec{Env: map[string]string{guest.FencedVariable: "1"}}
	const show = "printf %s \"$" + guest.FencedVariable + "\""

	p := newTestProvider(t, testConfig(t))
	running(t, p, "confined", v1alpha1.Spec{})
	if _, out := run(t, p, "confined", "sh", "-c", show); out != "1" {
		t.Errorf("confined, the variable is %q, want 1", out)
	}

	open := newTestProvider(t, testConfig(t))
	open.noLandlock = true
	running(t, open, "unconfined", claimed)
	if _, out := run(t, open, "unconfined", "sh", "-c", show); out != "" {
		t.Errorf("without Landlock, the variable is %q, want none", out)
	}
}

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
	// The host's /var is named by what is in it, not by itself: where TMPDIR is under /var, as on a
	// machine that keeps heavy jobs' scratch in /var/tmp, the folders the workspace is given put an
	// empty /var in its tree as their parent.
	hidden := []string{agent, cfg.StateDir, cfg.RuntimeDir, "/var/lib", "/var/log"}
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

// The proxy of a run on the PC's own network is at a port of the run's own and asks for a word of the
// run's own, which no command line holds. A connection that does not show it is carried nowhere.
func TestUnisolated_TheProxyPortAsksForTheRunsOwnWord(t *testing.T) {
	requireSandbox(t)
	addr := hostAddr(t)
	web := httpListener(t, addr)
	cfg := testConfig(t)
	opening(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "one", unisolatedSpec(openBot))
	running(t, p, "two", unisolatedSpec(openBot))
	named := func(name v1alpha1.Name) *url.URL {
		_, out := run(t, p, name, "bash", "-c", `printf %s "$HTTP_PROXY"`)
		proxy, err := url.Parse(out)
		require.NoError(t, err)
		require.NotNil(t, proxy.User, "the proxy variables name a word: %q", out)
		return proxy
	}

	one, two := named("one"), named("two")

	word, _ := one.User.Password()
	other, _ := two.User.Password()
	assert.GreaterOrEqual(t, len(word), 26)
	assert.NotEqual(t, word, other)
	assert.NotEqual(t, strconv.Itoa(guest.ProxyPort), one.Port())
	for pid := range sandboxProcesses(t, runOf(p, "one")) {
		line, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err == nil {
			assert.NotContains(t, string(line), word)
		}
	}
	through := func(proxy string) string {
		_, out := run(t, p, "one", "bash", "-c", `curl -s -o /dev/null -w '%{http_code}' -x "$1" "$2"`, "-", proxy, "http://"+web.String()+"/")
		return out
	}
	assert.Equal(t, "407", through("http://"+one.Host))
	assert.Equal(t, "407", through("http://garam:"+other+"@"+one.Host))
	assert.Equal(t, "200", through(one.String()))
	// As git asks: first with nothing, then again with the word.
	_, out := run(t, p, "one", "bash", "-c", `curl -s -o /dev/null -w '%{http_code}' --proxy-anyauth "$1"`, "-", "http://"+web.String()+"/")
	assert.Equal(t, "200", out)
	_, said := run(t, p, "one", "bash", "-c", `curl -s -x "$1" "$2"`, "-", "http://"+one.Host, "http://"+web.String()+"/")
	assert.Contains(t, said, "unset for that command")
	assert.NotContains(t, said, word)
	tunnel := func(proxy string) string {
		_, out := run(t, p, "one", "bash", "-c", `curl -s -p -o /dev/null -w '%{http_connect}' -x "$1" "$2"`, "-", proxy, "http://"+web.String()+"/")
		return out
	}
	assert.Equal(t, "407", tunnel("http://"+one.Host))
	assert.Equal(t, "200", tunnel(one.String()))
}

// What the destination is sent holds nothing of the proxy's word, and neither does a log of the place or of the
// run.
func TestUnisolated_TheProxysWordReachesNoDestinationAndNoLog(t *testing.T) {
	requireSandbox(t)
	addr := hostAddr(t)
	listener, err := net.Listen("tcp", netip.AddrPortFrom(addr, 0).String())
	require.NoError(t, err)
	sent := make(chan http.Header, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { sent <- r.Header }), ReadHeaderTimeout: time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	cfg := testConfig(t)
	opening(&cfg)
	logs := logged(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "one", unisolatedSpec(openBot))
	_, named := run(t, p, "one", "bash", "-c", `printf %s "$HTTP_PROXY"`)
	proxy, err := url.Parse(named)
	require.NoError(t, err)
	word, _ := proxy.User.Password()
	require.NotEmpty(t, word)

	run(t, p, "one", "curl", "-s", "http://"+listener.Addr().String()+"/")
	run(t, p, "one", "curl", "-s", "-x", "http://garam:wrong@"+proxy.Host, "http://"+listener.Addr().String()+"/")

	header := <-sent
	assert.Empty(t, header.Get("Proxy-Authorization"))
	ran, err := os.ReadFile(filepath.Join(p.cfg.dir("one"), "log"))
	require.NoError(t, err)
	assert.NotContains(t, string(ran), word)
	assert.NotContains(t, logs.String(), word)
}

// A program that cannot give the proxy's password goes out directly once the proxy variables are unset for
// it, on a run on the PC's own network. With them, what is bound for a secret goes to the PC's egress
// gateway, which puts the secret in.
func TestUnisolated_ACommandWithTheProxyVariablesUnsetGoesOutDirectly(t *testing.T) {
	requireSandbox(t)
	addr := hostAddr(t)
	web := httpListener(t, addr)
	cfg := testConfig(t)
	opening(&cfg)
	cfg.EgressGateway = outsideTmp(t)
	connects := fakeGateway(t, cfg.EgressGateway, "gamma", "")
	require.NoError(t, egresssocket.WriteHosts(cfg.EgressGateway, "gamma", []string{web.String()}))
	p := newTestProvider(t, cfg)
	spec := unisolatedSpec(openBot)
	spec.Labels[LabelBotName] = "gamma"
	running(t, p, "gamma", spec)
	const unset = `env -u HTTP_PROXY -u HTTPS_PROXY -u ALL_PROXY -u http_proxy -u https_proxy -u all_proxy `
	get := `curl -s -o /dev/null -w '%{http_code}' -m 5 http://` + web.String() + `/`

	_, direct := run(t, p, "gamma", "bash", "-c", unset+get)

	assert.Equal(t, "200", direct)
	assert.Empty(t, connects, "a direct request reaches no gateway")

	run(t, p, "gamma", "bash", "-c", get)

	select {
	case connect := <-connects:
		assert.Equal(t, "CONNECT "+web.String(), connect)
	case <-time.After(5 * time.Second):
		t.Fatal("the request with the proxy variables did not reach the gateway")
	}
}

// A workspace with a network of its own reaches its proxy with no user or password, as a program that can
// give none does.
func TestSandbox_ReachesItsProxyWithNoUserOrPassword(t *testing.T) {
	requireSandbox(t)
	addr := hostAddr(t)
	web := httpListener(t, addr)
	p := newTestProvider(t, testConfig(t))
	rule := v1alpha1.EgressRule{Prefix: netip.PrefixFrom(addr, addr.BitLen()), Protocol: v1alpha1.ProtocolTCP}
	running(t, p, "one", v1alpha1.Spec{Egress: []v1alpha1.EgressRule{rule}})

	_, named := run(t, p, "one", "bash", "-c", `printf %s "$HTTP_PROXY ${GARAM_BOT_PROXY_ASKS-none}"`)
	_, out := run(t, p, "one", "bash", "-c", `curl -s -o /dev/null -w '%{http_code}' -x "http://127.0.0.1:3128" "$1"`, "-", "http://"+web.String()+"/")

	assert.Equal(t, "http://127.0.0.1:3128 none", named)
	assert.Equal(t, "200", out)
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

// TestNew_StartsNoUnsandboxedWorkspaceByItself holds that a restart in developer mode leaves a
// workspace of before stopped until its caller, which knows whether the Bot requires a sandbox, asks.
func TestNew_StartsNoUnsandboxedWorkspaceByItself(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	first := newTestProvider(t, cfg)
	running(t, first, "kept", v1alpha1.Spec{})
	_ = first.Close()

	cfg.Unsandboxed = true
	second := newTestProvider(t, cfg)
	ws, err := second.Get(t.Context(), "kept")
	if err != nil || ws.Status.Phase != v1alpha1.PhaseStopped {
		t.Fatalf("after the restart in developer mode: %+v, %v, want it stopped", ws.Status, err)
	}
	if _, err := second.Start(t.Context(), "kept"); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, second, "kept", v1alpha1.PhaseRunning)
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

// outsideTmp is a folder of the host the sandbox does not show at the same path: under /var/tmp, since
// the sandbox's /tmp is a folder of its own, where a path made under the test's temp folder would be
// absent for that reason alone.
func outsideTmp(t *testing.T) string {
	t.Helper()
	if err := os.MkdirAll("/var/tmp/garam", 0o700); err != nil {
		t.Skipf("no /var/tmp/garam: %v", err)
	}
	dir, err := os.MkdirTemp("/var/tmp/garam", "hw")
	if err != nil {
		t.Skipf("no folder under /var/tmp/garam: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// TestSandbox_ReachesNoOtherWorkspacesFolderByPath holds that a workspace cannot read, list, write or
// connect to what another workspace keeps on the host, by its path, by a link it plants or by a walk
// up through DataPath, and sees its own data at DataPath alone (ADR-0253).
func TestSandbox_ReachesNoOtherWorkspacesFolderByPath(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	root := outsideTmp(t)
	cfg.StateDir, cfg.RuntimeDir = filepath.Join(root, "state"), filepath.Join(root, "run")
	p := newTestProvider(t, cfg)
	running(t, p, "alpha", v1alpha1.Spec{})
	running(t, p, "beta", v1alpha1.Spec{})
	if code, out := run(t, p, "beta", "sh", "-c", "echo secret > "+v1alpha1.DataPath+"/own"); code != 0 {
		t.Fatalf("beta writes its own data: exit %d: %s", code, out)
	}
	betaData := filepath.Join(cfg.dir("beta"), "data")
	if code, out := run(t, p, "alpha", "ln", "-s", betaData, v1alpha1.DataPath+"/link"); code != 0 {
		t.Fatalf("alpha plants a link: exit %d: %s", code, out)
	}
	up := v1alpha1.DataPath + "/" + strings.Repeat("../", 8)
	for name, argv := range map[string][]string{
		"read by its path":              {"cat", filepath.Join(betaData, "own")},
		"list by its path":              {"ls", betaData},
		"list the state folder":         {"ls", cfg.StateDir},
		"list the place folder":         {"ls", cfg.placeDir()},
		"list the runtime folder":       {"ls", cfg.RuntimeDir},
		"read through a planted link":   {"cat", v1alpha1.DataPath + "/link/own"},
		"list through a planted link":   {"ls", v1alpha1.DataPath + "/link/"},
		"read by a walk up from /data":  {"cat", up + strings.TrimPrefix(filepath.Join(betaData, "own"), "/")},
		"write by its path":             {"sh", "-c", "echo planted > " + filepath.Join(betaData, "planted")},
		"write through a planted link":  {"sh", "-c", "echo planted > " + v1alpha1.DataPath + "/link/planted"},
		"remove by its path":            {"rm", filepath.Join(betaData, "own")},
		"connect to its control socket": {guestHelperPath, "unix-connect", cfg.controlSocket("beta")},
	} {
		if code, out := run(t, p, "alpha", argv...); code == 0 {
			t.Errorf("alpha %s (%q): exit 0, want a refusal; it printed %q", name, argv, out)
		}
	}
	got, err := os.ReadFile(filepath.Join(betaData, "own"))
	if err != nil || string(got) != "secret\n" {
		t.Errorf("beta's file is %q, %v; want it untouched", got, err)
	}
	if _, err := os.Stat(filepath.Join(betaData, "planted")); err == nil {
		t.Error("alpha planted a file in beta's data")
	}
}

// TestSandbox_ReachesTheGatewayThroughItsOwnBotsSocketsAlone holds that a workspace whose Bot goes
// through the PC's egress gateway connects by path to none of the gateway's sockets: not another
// Bot's proxy or LLM socket, which would let it send as that Bot and be bound to its key, not the
// gateway's control socket, which would let it set its own table, not the desktop's token broker,
// which would let it ask for any bot's app connection token (garam ADR-0346 decision 1), and not its
// own Bot's either, which it reaches through its proxy alone. Through its proxy it reaches its own
// Bot's destinations and not another's (bot ADR 0096 decision 5). The same holds for the sockets of
// the gateway's release before the one in use, which the desktop runs beside it for a while.
func TestSandbox_ReachesTheGatewayThroughItsOwnBotsSocketsAlone(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	gateway := outsideTmp(t)
	inUse, before := filepath.Join(gateway, "a1b2c3"), filepath.Join(gateway, "0a0b0c")
	for _, dir := range []string{inUse, before} {
		if err := os.MkdirAll(egresssocket.Sockets(dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join("a1b2c3", "sock"), egresssocket.Sockets(gateway)); err != nil {
		t.Fatal(err)
	}
	fakeGateway(t, before, "alpha", "")
	fakeGateway(t, before, "beta", "")
	alpha := fakeGateway(t, gateway, "alpha", "")
	beta := fakeGateway(t, gateway, "beta", "")
	if err := egresssocket.WriteHosts(gateway, "alpha", []string{"alpha.example.com"}); err != nil {
		t.Fatal(err)
	}
	// beta's destination is an address, so that alpha's refusal of it reads no resolver.
	if err := egresssocket.WriteHosts(gateway, "beta", []string{"203.0.113.7"}); err != nil {
		t.Fatal(err)
	}
	keeper, asked := filepath.Join(before, "keeper"), filepath.Join(gateway, "app-broker")
	for _, path := range []string{
		egresssocket.Control(gateway), egresssocket.TokenBroker(gateway), egresssocket.Control(before), egresssocket.TokenBroker(before), keeper, asked,
	} {
		l, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
	}
	link := egresssocket.LLM(gateway, "gamma")
	if err := os.Symlink(filepath.Base(egresssocket.LLM(gateway, "beta")), link); err != nil {
		t.Fatal(err)
	}
	cfg.EgressGateway = gateway
	p := newTestProvider(t, cfg)
	running(t, p, "gamma", v1alpha1.Spec{Labels: map[string]string{LabelBotName: "gamma"}})
	for _, argv := range [][]string{
		{guestHelperPath, "unix-connect", link}, {guestHelperPath, "unix-connect", egresssocket.LLM(gateway, "beta")},
		{"ls", egresssocket.Sockets(gateway)}, {"rm", link},
		{"ln", "-sfn", filepath.Base(egresssocket.LLM(gateway, "alpha")), link}, {"ln", "-s", egresssocket.LLM(gateway, "alpha"), egresssocket.LLM(gateway, "delta")},
	} {
		if code, out := run(t, p, "gamma", argv...); code == 0 {
			t.Errorf("gamma, whose LLM socket is a link to beta's, runs %q: exit 0, want a refusal; it printed %q", argv, out)
		}
	}
	if code, out := run(t, p, "gamma", guestHelperPath, "egress-connect", "203.0.113.7:443"); code != exitRefused {
		t.Errorf("gamma reaches beta's destination: exit %d, want %d: %s", code, exitRefused, out)
	}
	if made, err := os.Lstat(egresssocket.LLM(gateway, "delta")); err == nil {
		t.Errorf("gamma made %v in the gateway's folder", made)
	}
	if at, err := os.Readlink(link); err != nil || at != filepath.Base(egresssocket.LLM(gateway, "beta")) {
		t.Errorf("gamma's link is %q, %v; want it untouched", at, err)
	}
	running(t, p, "alpha", v1alpha1.Spec{Labels: map[string]string{LabelBotName: "alpha"}})
	running(t, p, "beta", v1alpha1.Spec{Labels: map[string]string{LabelBotName: "beta"}})

	for name, path := range map[string]string{
		"beta's proxy socket":   egresssocket.Proxy(gateway, "beta"),
		"beta's LLM socket":     egresssocket.LLM(gateway, "beta"),
		"the control socket":    egresssocket.Control(gateway),
		"the token broker":      egresssocket.TokenBroker(gateway),
		"its own proxy socket":  egresssocket.Proxy(gateway, "alpha"),
		"its own LLM socket":    egresssocket.LLM(gateway, "alpha"),
		"the gateway's folder":  egresssocket.Sockets(gateway),
		"beta's egress folder":  filepath.Join(cfg.egressDir("beta"), egressSocketName),
		"beta's control socket": cfg.controlSocket("beta"),

		"the control socket in use, by its own path": egresssocket.Control(inUse),
		"beta's LLM socket, by its own path":         egresssocket.LLM(inUse, "beta"),
		"beta's proxy socket of before":              egresssocket.Proxy(before, "beta"),
		"its own proxy socket of before":             egresssocket.Proxy(before, "alpha"),
		"its own LLM socket of before":               egresssocket.LLM(before, "alpha"),
		"the control socket of before":               egresssocket.Control(before),
		"the token broker of before":                 egresssocket.TokenBroker(before),
		"the gateway's keeper":                       keeper,
		"the desktop's token broker":                 asked,
	} {
		if code, out := run(t, p, "alpha", guestHelperPath, "unix-connect", path); code == 0 {
			t.Errorf("alpha connects to %s at %s: exit 0, want a refusal; it printed %q", name, path, out)
		}
	}
	// The control: a connection by path is refused for the gateway's sockets alone, since alpha
	// connects to its own proxy's socket.
	if code, out := run(t, p, "alpha", guestHelperPath, "unix-connect", egressMount+"/"+egressSocketName); code != 0 {
		t.Fatalf("alpha connects to its own proxy's socket: exit %d: %s", code, out)
	}
	for _, dir := range []string{egresssocket.Sockets(gateway), gateway, inUse, before, egresssocket.Sockets(before)} {
		if code, out := run(t, p, "alpha", "ls", dir); code == 0 {
			t.Errorf("alpha lists %s of the gateway's: exit 0, want a refusal; it printed %q", dir, out)
		}
	}
	if code, out := run(t, p, "alpha", guestHelperPath, "egress-connect", "alpha.example.com:443"); code != 0 {
		t.Fatalf("alpha reaches its own Bot's destination through its proxy: exit %d: %s", code, out)
	}
	if got := <-alpha; got != "CONNECT alpha.example.com:443" {
		t.Errorf("alpha's proxy socket was sent %q", got)
	}
	if code, out := run(t, p, "alpha", guestHelperPath, "egress-connect", "203.0.113.7:443"); code != exitRefused {
		t.Errorf("alpha reaches beta's destination: exit %d, want %d: %s", code, exitRefused, out)
	}
	if len(beta) != 0 {
		t.Errorf("alpha's proxy connected to beta's proxy socket: %q", <-beta)
	}
}

// TestNew_RefusesAReadOnlyPathThatShowsOtherBotsFolders holds that an operator cannot bind a folder of
// the place's own, or a folder holding or inside one, or a link that leads to one, into every workspace,
// and that a path of which that is true of an engine folder of the person's is left out and logged, while
// the place and its other read-only paths go on.
func TestNew_RefusesAReadOnlyPathThatShowsOtherBotsFolders(t *testing.T) {
	requireSandbox(t)
	base := testConfig(t)
	base.ClaudeAccounts = filepath.Join(filepath.Dir(base.StateDir), "accounts")
	base.EgressGateway = filepath.Join(shortDir(t), "state", "garam", "egress")
	home := shortDir(t)
	codex, dotfiles := filepath.Join(home, ".codex"), filepath.Join(shortDir(t), "dotfiles")
	base.LoginDir = filepath.Join(home, ".claude")
	base.Engines = map[string]Engine{
		"codex": {Entrypoint: base.Entrypoint, LoginDir: codex}, "opencode": {Entrypoint: base.Entrypoint},
	}
	opencode := filepath.Join(home, ".local", "share", "opencode")
	for _, dir := range []string{base.StateDir, base.RuntimeDir, base.ClaudeAccounts, base.EgressGateway, codex, filepath.Join(dotfiles, "claude")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dotfiles, "claude"), base.LoginDir); err != nil {
		t.Fatal(err)
	}
	later := filepath.Join(shortDir(t), "later", ".codex")
	base.Hidden = []string{later, opencode}
	links := shortDir(t)
	link := func(name, target string) string {
		path := filepath.Join(links, name)
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, path := range map[string]string{
		"the state folder":             base.StateDir,
		"inside the state folder":      filepath.Join(base.StateDir, base.Place, "alpha"),
		"holding the state":            filepath.Dir(base.StateDir),
		"the runtime folder":           base.RuntimeDir,
		"a link to the state folder":   link("state", base.StateDir),
		"below a link to the state":    filepath.Join(link("up", base.StateDir), "later"),
		"the egress gateway's folder":  base.EgressGateway,
		"its sockets":                  egresssocket.Sockets(base.EgressGateway),
		"holding the egress gateway":   filepath.Dir(filepath.Dir(base.EgressGateway)),
		"a link to the egress gateway": link("egress", base.EgressGateway),
	} {
		cfg := base
		cfg.ReadOnly = []string{path}
		if p, err := New(cfg); err == nil {
			_ = p.Close()
			t.Errorf("%s as a read-only path: no refusal", name)
		}
	}
	beside := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(beside, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"a hidden folder not yet there": later,
		"holding it before it is there": filepath.Dir(later),
		"the accounts folder":           base.ClaudeAccounts,
		"a link to the accounts folder": link("accounts", base.ClaudeAccounts),
		"the person's Claude folder":    base.LoginDir,
		"where a link has it":           filepath.Join(dotfiles, "claude"),
		"holding where a link has it":   dotfiles,
		"inside it":                     filepath.Join(base.LoginDir, "projects"),
		"the person's Codex folder":     codex,
		"a file in it":                  filepath.Join(codex, "auth.json"),
		"a link to it":                  link("codex", codex),
		"the person's opencode folder":  opencode,
		"holding it, not yet there":     filepath.Join(home, ".local", "share"),
		"the person's home":             home,
		"a link to the person's home":   link("home", home),
	} {
		cfg, log := base, &bytes.Buffer{}
		cfg.ReadOnly = []string{path, beside}
		cfg.Logger = slog.New(slog.NewTextHandler(log, nil))
		p, err := New(cfg)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(p.cfg.ReadOnly, []string{beside}) {
			t.Errorf("%s: the workspaces are shown %v", name, p.cfg.ReadOnly)
		}
		if !strings.Contains(log.String(), "level=ERROR") || !strings.Contains(log.String(), path) {
			t.Errorf("%s: logged %q", name, log)
		}
		_ = p.Close()
	}

	// Developer mode shows the folder whether or not it is named, and writable where it is not.
	cfg, log := base, &bytes.Buffer{}
	cfg.ReadOnly, cfg.Unsandboxed = []string{codex}, true
	cfg.Logger = slog.New(slog.NewTextHandler(log, nil))
	p, err := New(cfg)
	if err != nil {
		t.Fatalf("developer mode: %v", err)
	}
	defer p.Close()
	if !slices.Equal(p.cfg.ReadOnly, []string{codex}) {
		t.Errorf("developer mode leaves %s writable: %v", codex, p.cfg.ReadOnly)
	}
	if strings.Contains(log.String(), "no workspace is shown") || !strings.Contains(log.String(), codex) {
		t.Errorf("developer mode: logged %q", log)
	}
}

// TestNew_RefusesAnEgressGatewayEveryWorkspaceSees holds that the egress gateway's folder cannot lie
// in a folder every workspace sees, a system path or a login folder, by its path or by a link, where
// each workspace would connect to every Bot's sockets and the token broker by their paths. Developer
// mode, which isolates no Bot, is refused none.
func TestNew_RefusesAnEgressGatewayEveryWorkspaceSees(t *testing.T) {
	requireSandbox(t)
	base := testConfig(t)
	base.LoginDir = filepath.Join(shortDir(t), "claude")
	links := shortDir(t)
	toOpt := filepath.Join(links, "opt")
	if err := os.Symlink("/opt", toOpt); err != nil {
		t.Fatal(err)
	}
	for name, gateway := range map[string]string{
		"in /opt":              "/opt/garam/egress",
		"in /etc":              "/etc/garam/egress",
		"in /usr":              "/usr/share/garam/egress",
		"in the login folder":  filepath.Join(base.LoginDir, "egress"),
		"below a link to /opt": filepath.Join(toOpt, "garam", "egress"),
		"not absolute":         "state/garam/egress",
		"not clean":            filepath.Join(links, "a") + "/../egress",
		"the root":             "/",
	} {
		cfg := base
		cfg.EgressGateway = gateway
		if p, err := New(cfg); err == nil {
			_ = p.Close()
			t.Errorf("the egress gateway %s (%s): no refusal", name, gateway)
		}
	}
	cfg := base
	cfg.EgressGateway = filepath.Join(links, "egress")
	p, err := New(cfg)
	if err != nil {
		t.Fatalf("an egress gateway apart from every bound folder: %v", err)
	}
	_ = p.Close()
	cfg.EgressGateway = "/opt/garam/egress"
	cfg.Unsandboxed = true
	if p, err = New(cfg); err != nil {
		t.Fatalf("developer mode's egress gateway in /opt: %v", err)
	}
	_ = p.Close()
}

// TestCreate_RefusesASocketDirectoryOfOtherBotsFolders holds that a spec cannot bind another bot's
// folders, the egress gateway's among them, by path, by a link or by a path that is not clean and
// absolute, as a socket directory.
func TestCreate_RefusesASocketDirectoryOfOtherBotsFolders(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.EgressGateway = filepath.Join(shortDir(t), "egress")
	p := newTestProvider(t, cfg)
	link := filepath.Join(shortDir(t), "state")
	if err := os.Symlink(cfg.StateDir, link); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{
		cfg.StateDir, cfg.dir("beta"), cfg.RuntimeDir, link, filepath.Join(link, "x"),
		"relative/dir", cfg.StateDir + "/../state", "/",
		cfg.EgressGateway, egresssocket.Sockets(cfg.EgressGateway),
	} {
		spec := v1alpha1.Spec{Resources: resources, SocketDirs: []v1alpha1.SocketDir{{Host: host, Path: "/run/garam-tools"}}}
		if _, _, err := p.Create(t.Context(), "alpha", spec); !errors.Is(err, v1alpha1.ErrInvalid) {
			t.Errorf("Create with socket directory %s: %v, want ErrInvalid", host, err)
		}
	}
	// The control: a socket directory apart from every bot's folders is taken.
	spec := v1alpha1.Spec{Resources: resources, SocketDirs: []v1alpha1.SocketDir{{Host: shortDir(t), Path: "/run/garam-tools"}}}
	if _, _, err := p.Create(t.Context(), "alpha", spec); err != nil {
		t.Fatalf("Create with a socket directory of its own: %v", err)
	}
}

// A folder a Bot closed, left in /tmp, is opened and removed as the next run
// starts, and no link there is followed.
func TestSandbox_StartsOverAClosedFolderLeftInTmp(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "confined", v1alpha1.Spec{})
	code, out := run(t, p, "confined", "sh", "-c", "mkdir -p /tmp/a/b "+v1alpha1.DataPath+"/kept && touch /tmp/a/b/f "+
		v1alpha1.DataPath+"/kept/f && ln -s ../../../data/kept /tmp/a/link && chmod 500 "+v1alpha1.DataPath+"/kept /tmp/a/b /tmp/a")
	require.Zero(t, code, out)

	_, err := p.Stop(t.Context(), "confined", 5*time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "confined", v1alpha1.PhaseStopped)
	_, err = p.Start(t.Context(), "confined")
	require.NoError(t, err)
	waitPhase(t, p, "confined", v1alpha1.PhaseRunning)

	code, out = run(t, p, "confined", "test", "!", "-e", "/tmp/a")
	assert.Zero(t, code, out)
	code, out = run(t, p, "confined", "stat", "-c", "%a", v1alpha1.DataPath+"/kept")
	assert.Zero(t, code, out)
	assert.Equal(t, "500\n", out, "what a link names is not opened")
	code, out = run(t, p, "confined", "chmod", "700", v1alpha1.DataPath+"/kept")
	assert.Zero(t, code, out)
}

// What cannot be removed keeps no workspace from starting. A folder of the
// workspace's that takes no removal stands for it here.
func TestSandbox_WhatCannotBeRemovedKeepsNoRunFromStarting(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "confined", v1alpha1.Spec{})
	_, err := p.Stop(t.Context(), "confined", 5*time.Second)
	require.NoError(t, err)
	waitPhase(t, p, "confined", v1alpha1.PhaseStopped)
	dir := cfg.dir("confined")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "scratch"), 0o700))
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	done, err := p.layOut("confined", v1alpha1.Spec{Resources: resources})
	done()

	assert.NoError(t, err)
}

// A folder a Bot closed in its data keeps neither the folder nor the rest of
// the workspace from being deleted, and nothing outside it is touched.
func TestSandbox_DeletesAWorkspaceWithAClosedFolder(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	p := newTestProvider(t, cfg)
	running(t, p, "confined", v1alpha1.Spec{})
	outside := t.TempDir()
	kept := filepath.Join(outside, "kept")
	require.NoError(t, os.Mkdir(kept, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(kept, "f"), nil, 0o600))
	require.NoError(t, os.Chmod(kept, 0o500))
	t.Cleanup(func() { _ = os.Chmod(kept, 0o700) })
	// The Bot reaches its data and nothing of the host's: the link is read
	// by the host alone, as one that is followed there would be.
	code, out := run(t, p, "confined", "sh", "-c", "mkdir -p "+v1alpha1.DataPath+"/a/b && touch "+v1alpha1.DataPath+
		"/a/b/f && ln -s "+outside+" "+v1alpha1.DataPath+"/a/out && ln -s "+kept+" "+v1alpha1.DataPath+"/kept && chmod 500 "+
		v1alpha1.DataPath+"/a/b "+v1alpha1.DataPath+"/a")
	require.Zero(t, code, out)

	require.NoError(t, p.Delete(t.Context(), "confined"))

	assert.NoDirExists(t, cfg.dir("confined"))
	assert.FileExists(t, filepath.Join(kept, "f"))
	info, err := os.Stat(kept)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o500), info.Mode().Perm(), "what a link names is not opened")
}

// A command that outlives its timeout is killed by the helper, whichever of its threads started it.
func TestSandbox_ATimedOutCommandIsKilled(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	running(t, p, "one", v1alpha1.Spec{})

	const timeout, sleeps = time.Second, 20 * time.Second
	started := time.Now()
	var commands sync.WaitGroup
	for range 32 {
		commands.Go(func() {
			_, err := p.Exec(t.Context(), "one", v1alpha1.ExecRequest{Command: []string{"sleep", "20"}, Timeout: timeout})
			if err == nil || !strings.Contains(err.Error(), "outlived its timeout") {
				t.Errorf("Exec = %v, want it to outlive its timeout", err)
			}
		})
	}
	commands.Wait()

	if took := time.Since(started); took >= sleeps {
		var kernel unix.Utsname
		_ = unix.Uname(&kernel)
		t.Errorf("the commands ran out their %s on Linux %s, so their kill did not reach them", sleeps, unix.ByteSliceToString(kernel.Release[:]))
	}
}
