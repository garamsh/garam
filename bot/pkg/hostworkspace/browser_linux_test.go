package hostworkspace

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/hostnet"
)

// browserBuildVariable names the pinned chrome-headless-shell the browser tests run; they skip
// where it is unset.
const browserBuildVariable = "GARAM_BOT_BROWSER"

// browserAnswerWithin is how long the browser has to answer a command.
const browserAnswerWithin = 30 * time.Second

// publicName and publicAddr are a host the tests list and the address the system's lookup would give
// it: a public address, which the network the tests give the proxy answers with the test's own server.
const (
	publicName = "allowed.test"
	pageMarker = "page served through the gateway"
)

var publicAddr = netip.MustParseAddr("93.184.216.34")

// outside is the network the browser's egress proxy reaches in these tests: names that resolve where
// a test says, and a server of the test's own at the public address, so that what is under test is
// the rules above the network and not the internet.
type outside struct {
	server *httptest.Server
	mu     sync.Mutex
	hits   []string // the Host of each request the server answered
	dialed []netip.AddrPort
	names  map[string][]netip.Addr
}

func newOutside(t *testing.T) *outside {
	t.Helper()
	o := &outside{names: map[string][]netip.Addr{publicName: {publicAddr}}}
	o.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.mu.Lock()
		o.hits = append(o.hits, r.Host)
		o.mu.Unlock()
		fmt.Fprintf(w, "<html><body>%s</body></html>", pageMarker)
	}))
	t.Cleanup(o.server.Close)

	return o
}

func (o *outside) network() hostnet.Net {
	return hostnet.Net{
		LookupIP: func(_ context.Context, host string) ([]netip.Addr, error) {
			if addrs, ok := o.names[host]; ok {
				return addrs, nil
			}
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		},
		DialAddr: func(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
			o.mu.Lock()
			o.dialed = append(o.dialed, addr)
			o.mu.Unlock()
			if addr.Addr() != publicAddr {
				return nil, fmt.Errorf("the test network has no route to %s", addr)
			}
			var d net.Dialer
			return d.DialContext(ctx, "tcp", o.server.Listener.Addr().String())
		},
	}
}

func (o *outside) seen() (hits []string, dialed []netip.AddrPort) {
	o.mu.Lock()
	defer o.mu.Unlock()

	return append(hits, o.hits...), append(dialed, o.dialed...)
}

// browserSpec is a spec over fresh folders, running the build named by the environment.
func browserSpec(t *testing.T, hosts ...string) BrowserSpec {
	t.Helper()
	root := shortDir(t)
	spec := BrowserSpec{
		Executable: "/usr/bin/true",
		Profile:    root + "/profile",
		Downloads:  root + "/downloads",
		Hosts:      hosts,
		RuntimeDir: root,
	}
	for _, d := range []string{spec.Profile, spec.Downloads} {
		require.NoError(t, os.Mkdir(d, 0o700))
	}

	return spec
}

func newBrowserSandbox(t *testing.T) *Sandbox {
	t.Helper()
	requireSandbox(t)
	helper, err := os.Executable()
	require.NoError(t, err)
	s, err := NewSandbox(SandboxConfig{Helper: helper, HelperArgs: []string{"sandbox-guest"}})
	require.NoError(t, err)

	return s
}

// lockedBuffer is a writer the sandbox's output goes to while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// TestBrowser_WritesOnlyUnderItsFolders holds that the browser sandbox writes under its profile, its
// downloads folder and /tmp alone, and leaves a file it makes without the execute bit.
func TestBrowser_WritesOnlyUnderItsFolders(t *testing.T) {
	s := newBrowserSandbox(t)
	spec := browserSpec(t)
	log := &lockedBuffer{}
	spec.Log = log
	script := `
for p in /workspace/profile/a /workspace/downloads/a /tmp/a /etc/a /usr/a /escape /.garam/a /workspace/a /browser/a /run/a; do
  if (echo x > $p) 2>/dev/null; then echo "wrote $p"; else echo "refused $p"; fi
done
stat -c 'mode %a' /workspace/downloads/a
`
	b, err := s.startBrowserCommand(spec, []string{"sh", "-c", script})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	select {
	case <-b.Done():
	case <-time.After(30 * time.Second):
		t.Fatalf("the sandbox did not end; its output:\n%s", log)
	}
	require.NoError(t, b.Err(), log.String())

	out := log.String()
	for _, p := range []string{"/workspace/profile/a", "/workspace/downloads/a", "/tmp/a"} {
		assert.Contains(t, out, "wrote "+p+"\n")
	}
	for _, p := range []string{"/etc/a", "/usr/a", "/escape", "/.garam/a", "/workspace/a", "/browser/a", "/run/a"} {
		assert.Contains(t, out, "refused "+p+"\n")
	}
	assert.Contains(t, out, "mode 600\n", "a file made in the downloads folder has no execute bit")
	_, err = os.Stat(spec.Downloads + "/a")
	assert.NoError(t, err, "the file is in the host's folder")
}

// TestBrowser_HasNoWayOutButItsHosts holds that the sandbox's one way out is the proxy at the proxy
// port, and that this proxy answers a request for a listed name at port 80 and refuses every
// other: the node's address, a loopback or private literal, a listed name that resolves to a private
// address, a name off the list, and a listed name on another port. A direct connection to a public
// address, with no proxy, reaches nothing.
func TestBrowser_HasNoWayOutButItsHosts(t *testing.T) {
	s := newBrowserSandbox(t)
	o := newOutside(t)
	node := nodeAddress(t)
	o.names["private.test"] = []netip.Addr{netip.MustParseAddr("10.1.2.3")}
	o.names["other.test"] = []netip.Addr{publicAddr}
	spec := browserSpec(t, publicName, "private.test")
	spec.Network = o.network()
	log := &lockedBuffer{}
	spec.Log = log
	// bash's /dev/tcp opens a connection with no proxy: the sandbox's own network is loopback alone.
	// Each request below is a plain http one to the proxy, and its status line is what is printed.
	script := `
if (exec 3<>/dev/tcp/93.184.216.34/80) 2>/dev/null; then echo "direct reachable"; else echo "direct refused"; fi
ask() {
  exec 3<>/dev/tcp/127.0.0.1/3128 || { echo "$1 -> no proxy"; return; }
  printf 'GET http://%s/ HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n' "$1" "$1" >&3
  read -r line <&3
  echo "$1 -> ${line%$'\r'}"
  exec 3>&-
}
for host in ` + publicName + ` ` + publicName + `:8080 private.test other.test 127.0.0.1 10.1.2.3 ` + node.String() + `; do ask "$host"; done
`
	b, err := s.startBrowserCommand(spec, []string{"bash", "-c", script})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	select {
	case <-b.Done():
	case <-time.After(30 * time.Second):
		t.Fatalf("the sandbox did not end; its output:\n%s", log)
	}
	out := log.String()
	assert.Contains(t, out, "direct refused\n")
	assert.Contains(t, out, publicName+" -> HTTP/1.1 200 OK\n")
	for _, host := range []string{publicName + ":8080", "private.test", "other.test", "127.0.0.1", "10.1.2.3", node.String()} {
		assert.Contains(t, out, host+" -> HTTP/1.1 403 Forbidden\n")
	}
	hits, dialed := o.seen()
	assert.Equal(t, []string{publicName}, hits)
	assert.Equal(t, []netip.AddrPort{netip.AddrPortFrom(publicAddr, 80)}, dialed)
}

// waitDone waits for the sandbox of b to end.
func waitDone(t *testing.T, b *Browser, log *lockedBuffer) {
	t.Helper()
	select {
	case <-b.Done():
	case <-time.After(30 * time.Second):
		t.Fatalf("the sandbox did not end; its output:\n%s", log)
	}
}

// TestBrowser_EndsAndReleases holds that a sandbox that ends on its own, with a failing code, closes
// Done and answers it in Err, and that its egress folder is removed and its pipe closed.
func TestBrowser_EndsAndReleases(t *testing.T) {
	s := newBrowserSandbox(t)
	spec := browserSpec(t)
	log := &lockedBuffer{}
	spec.Log = log
	b, err := s.startBrowserCommand(spec, []string{"sh", "-c", "exit 3"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	waitDone(t, b, log)

	var exit *exec.ExitError
	require.ErrorAs(t, b.Err(), &exit)
	assert.Equal(t, 3, exit.ExitCode())
	_, err = os.Stat(b.egressDir)
	assert.ErrorIs(t, err, os.ErrNotExist, "the egress folder is removed")
	entries, err := os.ReadDir(spec.RuntimeDir)
	require.NoError(t, err)
	for _, e := range entries {
		assert.False(t, strings.HasPrefix(e.Name(), "browser-"), "%s is left in the runtime folder", e.Name())
	}
	_, err = b.Write([]byte("{}\x00"))
	assert.ErrorIs(t, err, os.ErrClosed, "the commands' pipe is closed")
	_, err = b.Read(make([]byte, 1))
	assert.ErrorIs(t, err, os.ErrClosed, "the answers' pipe is closed")
	assert.NoError(t, b.Close(), "Close of an ended sandbox")
}

// TestBrowser_CloseEndsTheWholeProcessGroup holds that Close kills what the sandbox runs and its
// process group with it, and returns once it has ended.
func TestBrowser_CloseEndsTheWholeProcessGroup(t *testing.T) {
	s := newBrowserSandbox(t)
	spec := browserSpec(t)
	log := &lockedBuffer{}
	spec.Log = log
	b, err := s.startBrowserCommand(spec, []string{"sh", "-c", "sleep 300 & sleep 300"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = b.Close() })
	require.Eventually(t, func() bool { return syscall.Kill(-b.pid, 0) == nil }, 10*time.Second, 20*time.Millisecond)
	select {
	case <-b.Done():
		t.Fatalf("the sandbox ended by itself:\n%s", log)
	default:
	}

	closed := make(chan error, 1)
	go func() { closed <- b.Close() }()
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("Close did not return")
	}
	select {
	case <-b.Done():
	default:
		t.Fatal("Close returned before the sandbox ended")
	}
	// The leader is reaped, and the rest of the group is killed with it but is reaped by init in its own
	// time: a member that is dying still answers signal 0, so the group is waited on until it is gone.
	assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(-b.pid, 0), syscall.ESRCH) },
		10*time.Second, 20*time.Millisecond, "no process of the group is left")
	var exit *exec.ExitError
	require.ErrorAs(t, b.Err(), &exit)
	assert.True(t, exit.Sys().(syscall.WaitStatus).Signaled(), "the sandbox was killed")
}

// devtools is a client of the browser's debugging pipe.
type devtools struct {
	t      *testing.T
	b      *Browser
	reader *bufio.Reader
	next   int
}

func newDevtools(t *testing.T, b *Browser) *devtools {
	return &devtools{t: t, b: b, reader: bufio.NewReader(b)}
}

type devtoolsMessage struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// call sends a command, in the session where one is given, and answers its result.
func (d *devtools) call(session, method string, params any) json.RawMessage {
	d.t.Helper()
	d.next++
	msg := map[string]any{"id": d.next, "method": method, "params": params}
	if session != "" {
		msg["sessionId"] = session
	}
	raw, err := json.Marshal(msg)
	require.NoError(d.t, err)
	_, err = d.b.Write(append(raw, 0))
	require.NoError(d.t, err)
	require.NoError(d.t, d.b.fromBrowser.SetReadDeadline(time.Now().Add(browserAnswerWithin)))
	for {
		line, err := d.reader.ReadBytes(0)
		require.NoError(d.t, err, "the browser's pipe ended before it answered %s", method)
		var answer devtoolsMessage
		require.NoError(d.t, json.Unmarshal(bytes.TrimRight(line, "\x00"), &answer))
		if answer.ID != d.next {
			continue // an event, or the answer to nothing asked
		}
		if answer.Error != nil {
			d.t.Fatalf("%s: %s", method, answer.Error.Message)
		}
		return answer.Result
	}
}

// page opens a page of the browser and answers its session.
func (d *devtools) page() string {
	d.t.Helper()
	var target struct {
		TargetID string `json:"targetId"`
	}
	require.NoError(d.t, json.Unmarshal(d.call("", "Target.createTarget", map[string]any{"url": "about:blank"}), &target))
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	require.NoError(d.t, json.Unmarshal(d.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}), &attached))
	d.call(attached.SessionID, "Page.enable", map[string]any{})

	return attached.SessionID
}

// visit navigates the session to url and answers the navigation's error text, empty where the page
// loaded, and the text of the page that is shown.
func (d *devtools) visit(session, url string) (errorText, text string) {
	d.t.Helper()
	var nav struct {
		ErrorText string `json:"errorText"`
	}
	require.NoError(d.t, json.Unmarshal(d.call(session, "Page.navigate", map[string]any{"url": url}), &nav))
	deadline := time.Now().Add(20 * time.Second)
	for {
		var state struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		require.NoError(d.t, json.Unmarshal(d.call(session, "Runtime.evaluate", map[string]any{
			"expression":    `document.readyState + "|" + (document.body ? document.body.innerText : "")`,
			"returnByValue": true,
		}), &state))
		ready, body, _ := strings.Cut(state.Result.Value, "|")
		if ready == "complete" || time.Now().After(deadline) {
			return nav.ErrorText, body
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// startBrowser starts the pinned build in the sandbox of spec, skipping where none is named.
func startBrowser(t *testing.T, s *Sandbox, spec BrowserSpec) *devtools {
	t.Helper()
	build := os.Getenv(browserBuildVariable)
	if build == "" && os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
		t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but %s names no chrome-headless-shell build", browserBuildVariable)
	}
	if build == "" {
		t.Skipf("%s names no chrome-headless-shell build", browserBuildVariable)
	}
	spec.Executable = build
	log := &lockedBuffer{}
	spec.Log = log
	b, err := s.StartBrowser(spec)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = b.Close()
		if t.Failed() {
			t.Logf("the browser's output:\n%s", log)
		}
	})

	return newDevtools(t, b)
}

// TestBrowser_ServesAPageFromAnAllowedHost holds that the browser loads a page of a listed host
// through the proxy at the proxy port, with its own sandbox on.
func TestBrowser_ServesAPageFromAnAllowedHost(t *testing.T) {
	s := newBrowserSandbox(t)
	o := newOutside(t)
	spec := browserSpec(t, publicName)
	spec.Network = o.network()
	d := startBrowser(t, s, spec)

	errorText, text := d.visit(d.page(), "http://"+publicName+"/")
	assert.Empty(t, errorText)
	assert.Equal(t, pageMarker, strings.TrimSpace(text))
	hits, dialed := o.seen()
	assert.Equal(t, []string{publicName}, hits)
	assert.Equal(t, []netip.AddrPort{netip.AddrPortFrom(publicAddr, 80)}, dialed)
}

// nodeAddress is an address of the PC that is not a loopback one.
func nodeAddress(t *testing.T) netip.Addr {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, a := range addrs {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil && !prefix.Addr().IsLoopback() && prefix.Addr().Is4() {
			return prefix.Addr()
		}
	}
	t.Skip("the PC has no address but loopback")

	return netip.Addr{}
}

// TestBrowser_RefusesWhatItsRulesDoNot holds that a request to a loopback, private or node address,
// by a literal or by a listed name that resolves to one, and a request to a host off the list, are
// refused by the proxy and reach nothing.
func TestBrowser_RefusesWhatItsRulesDoNot(t *testing.T) {
	s := newBrowserSandbox(t)
	o := newOutside(t)
	node := nodeAddress(t)
	o.names["loopback.test"] = []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	o.names["private.test"] = []netip.Addr{netip.MustParseAddr("10.1.2.3")}
	o.names["node.test"] = []netip.Addr{node}
	o.names["other.test"] = []netip.Addr{publicAddr}
	spec := browserSpec(t, publicName, "loopback.test", "private.test", "node.test")
	spec.Network = o.network()
	d := startBrowser(t, s, spec)
	session := d.page()

	_, loopbackPort, _ := net.SplitHostPort(o.server.Listener.Addr().String())
	for name, url := range map[string]string{
		"a loopback literal":       "http://127.0.0.1:" + loopbackPort + "/",
		"a private literal":        "http://10.1.2.3/",
		"the node's address":       "http://" + node.String() + "/",
		"a name of a loopback":     "http://loopback.test/",
		"a name of a private one":  "http://private.test/",
		"a name of the node":       "http://node.test/",
		"a host off the list":      "http://other.test/",
		"a host off the list, tls": "https://other.test/",
	} {
		errorText, text := d.visit(session, url)
		assert.NotContains(t, text, pageMarker, name)
		assert.True(t, errorText != "" || strings.Contains(text, "do not allow"), "%s: error %q, page %q", name, errorText, text)
	}
	hits, dialed := o.seen()
	assert.Empty(t, hits, "no refused request reached a server")
	assert.Empty(t, dialed, "no refused request was dialled")
}
