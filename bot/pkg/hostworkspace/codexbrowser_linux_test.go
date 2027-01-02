package hostworkspace_test

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/loginrun"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// codexScript stands in for codex's two sign-ins: the browser one, which listens on its sandbox's
// loopback and names REDIRECT, and the device one.
const codexScript = `#!/usr/bin/python3 -I
import http.server, os, sys, time, urllib.parse

def keep():
    with open(os.path.join(os.environ["CODEX_HOME"], "auth.json"), "w") as f:
        f.write("{}")

if "--device-auth" in sys.argv:
    print("https://auth.openai.com/codex/device\nABCD-1234", flush=True)
    time.sleep(0.5)
    keep()
    sys.exit(0)

done = []

class Page(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def answer(self, status, body, location=None):
        self.send_response(status)
        if location:
            self.send_header("Location", location)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        address = urllib.parse.urlparse(self.path)
        if address.path == "/success":
            self.answer(200, b"signed in" + b"." * 200000)
            done.append(True)
        elif urllib.parse.parse_qs(address.query).get("state") == ["s1"]:
            keep()
            self.answer(302, b"", "http://localhost:1455/success?id_token=SECRET")
        else:
            self.answer(400, b"State mismatch")

server = http.server.HTTPServer(("127.0.0.1", 1455), Page)
print("Starting local login server on http://localhost:1455.")
print("https://auth.openai.com/oauth/authorize?state=s1&redirect_uri=" + urllib.parse.quote("REDIRECT", safe=""), flush=True)
while not done:
    server.handle_request()
`

const codexReturn = "http://127.0.0.1:1455/auth/callback"

// browserSignIn is a daemon's engines on a scripted codex whose page sends the browser to redirect,
// the address they listen at, and what each sign-in ended with.
func browserSignIn(t *testing.T, redirect string, edits ...string) (*loginrun.Engines, string, daemon.LoginSignInHooks, *[]bool) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("the scripted engine needs /usr/bin/python3")
	}
	program := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.WriteFile(program, []byte(strings.NewReplacer(append(edits, "REDIRECT", redirect)...).Replace(codexScript)), 0o700)) //nolint:gosec // the engine is run
	p := hostworkspace.NewScriptedEnginePlace(t, program)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, l.Close())
	ended := &[]bool{}
	with := hooks
	with.Ended = func(signedIn bool) error {
		*ended = append(*ended, signedIn)
		return nil
	}

	return &loginrun.Engines{Provider: p, Callback: l.Addr().String()}, l.Addr().String(), with, ended
}

// browserRun starts a sign-in the person's browser comes back to. The engines are given the address to
// listen at alone, so where something else took the port since it was free the sign-in is made again at
// another.
func browserRun(t *testing.T) (daemon.LoginSignIn, string, *[]bool) {
	t.Helper()
	for left := 4; ; left-- {
		engines, address, with, ended := browserSignIn(t, codexReturn)
		run, err := engines.SignIn(asTheUser(t), "codex", hostworkspace.DefaultAccount, v1alpha1.MethodBrowser, with)
		require.NoError(t, err)
		if left == 0 || signsIn(t, run).UserCode() == "" || !taken(address) {
			t.Cleanup(run.End)
			return run, address, ended
		}
		run.End()
	}
}

// taken answers whether something listens at address, or holds its port.
func taken(address string) bool {
	l, err := net.Listen("tcp4", address)
	if err == nil {
		_ = l.Close()
	}
	return errors.Is(err, syscall.EADDRINUSE)
}

// listensHere answers whether this process listens at address. Another that took the port since this one
// left it, as a test of another package may, is not it.
func listensHere(t *testing.T, address string) bool {
	t.Helper()
	at, err := netip.ParseAddrPort(address)
	require.NoError(t, err)
	// The kernel writes an IPv4 address as the number that its bytes are in memory.
	ip := at.Addr().As4()
	local := fmt.Sprintf("%08X:%04X", binary.NativeEndian.Uint32(ip[:]), at.Port())
	sockets, err := os.ReadFile("/proc/self/net/tcp")
	require.NoError(t, err)
	const listening = "0A"
	held := map[string]bool{}
	for line := range strings.Lines(string(sockets)) {
		if f := strings.Fields(line); len(f) > 9 && f[1] == local && f[3] == listening {
			held["socket:["+f[9]+"]"] = true
		}
	}
	descriptors, err := os.ReadDir("/proc/self/fd")
	require.NoError(t, err)
	for _, d := range descriptors {
		// One that was closed since it was listed is no listener.
		if open, err := os.Readlink(filepath.Join("/proc/self/fd", d.Name())); err == nil && held[open] {
			return true
		}
	}
	return false
}

// asTheUser is the context of a request the person who runs the test made over the daemon's socket.
func asTheUser(t *testing.T) context.Context {
	t.Helper()
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = unix.Close(pair[1]) })
	file := os.NewFile(uintptr(pair[0]), "caller")
	defer file.Close()
	conn, err := net.FileConn(file)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return v1alpha1.ConnContext(t.Context(), conn)
}

// back is the person's browser coming back from the provider.
func back(t *testing.T, address, state string) (int, string) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+"/auth/callback?code=c&state="+state, nil)
	require.NoError(t, err)
	r.Host = "127.0.0.1:1455"
	res, err := (&http.Transport{DisableKeepAlives: true}).RoundTrip(r)
	require.NoError(t, err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	assert.Empty(t, res.Header.Get("Location"))

	return res.StatusCode, string(body)
}

func signsIn(t *testing.T, run daemon.LoginSignIn) daemon.LoginDeviceSignIn {
	t.Helper()
	device, ok := run.(daemon.LoginDeviceSignIn)
	require.True(t, ok)

	return device
}

func TestEngines_CodexIsSignedInByTheBrowserComingBackToThisPC(t *testing.T) {
	run, address, ended := browserRun(t)
	device := signsIn(t, run)
	assert.Empty(t, device.UserCode())
	assert.Contains(t, device.URL(), "auth.openai.com/oauth/authorize")

	status, body := back(t, address, "another")
	assert.Equal(t, http.StatusBadRequest, status, body)
	status, body = back(t, address, "s1")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "signed in"+strings.Repeat(".", 200000), body, "the page arrives whole though the engine ends with it")
	require.NoError(t, device.Wait(func() {}))
	assert.Equal(t, []bool{true}, *ended)
	assert.False(t, listensHere(t, address), "nothing listens once the sign-in ended")
}

func TestEngines_CodexsBrowserSignInListensOnlyWhileItRuns(t *testing.T) {
	run, address, ended := browserRun(t)
	require.True(t, listensHere(t, address))
	run.End()
	assert.False(t, listensHere(t, address))
	assert.Equal(t, []bool{false}, *ended)
}

func TestEngines_CodexShowsACodeWhereTheBrowserCannotComeBack(t *testing.T) {
	for name, tt := range map[string]struct {
		redirect string
		edits    []string
		taken    bool
		nobody   bool
	}{
		"another program holds the port":    {redirect: codexReturn, taken: true},
		"the engine names another address":  {redirect: "http://127.0.0.1:1457/auth/callback"},
		"the engine's page is elsewhere":    {redirect: codexReturn, edits: []string{"https://auth.openai.com/oauth", "https://auth.example/oauth"}},
		"the engine ends with no address":   {redirect: codexReturn, edits: []string{"server = http.server.HTTPServer", "sys.exit(1)\nserver = http.server.HTTPServer"}},
		"nobody is known to have asked for": {redirect: codexReturn, nobody: true},
	} {
		t.Run(name, func(t *testing.T) {
			engines, address, with, ended := browserSignIn(t, tt.redirect, tt.edits...)
			if tt.taken {
				held, err := net.Listen("tcp4", "127.0.0.1:0")
				require.NoError(t, err)
				defer held.Close()
				address = held.Addr().String()
				engines.Callback = address
			}
			ctx := asTheUser(t)
			if tt.nobody {
				ctx = t.Context()
			}
			run, err := engines.SignIn(ctx, "codex", hostworkspace.DefaultAccount, v1alpha1.MethodBrowser, with)
			require.NoError(t, err)
			t.Cleanup(run.End)
			device := signsIn(t, run)
			require.Equal(t, "ABCD-1234", device.UserCode())
			require.NoError(t, device.Wait(func() {}))
			assert.Equal(t, []bool{true}, *ended, "the sign-in ends once, however it was made")
			assert.Equal(t, tt.taken, listensHere(t, address), "the other program is this test, and the sign-in leaves the port")
		})
	}
}

// What a command last answered on its port is still on its way out when it ends.
func TestEngineCommand_HandsOnAllTheCommandAnsweredAsItEnded(t *testing.T) {
	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("the scripted engine needs /usr/bin/python3")
	}
	// More than the way back holds at once, and little enough for the command
	// to be done sending it before anything has read it.
	const size = 1 << 20
	program := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.WriteFile(program, []byte(`#!/usr/bin/python3 -I
import os, socket
listener = socket.create_server(("127.0.0.1", 1455))
print("ready", flush=True)
conn, _ = listener.accept()
conn.sendall(b"." * `+strconv.Itoa(size)+`)
conn.close()
with open(os.path.join(os.environ["CODEX_HOME"], "auth.json"), "w") as f:
    f.write("{}")
`), 0o700)) //nolint:gosec // the engine is run
	p := hostworkspace.NewScriptedEnginePlace(t, program)

	output, stdout := io.Pipe()
	var dial func(context.Context) (net.Conn, error)
	read := make(chan int64, 1)
	go func() {
		defer func() { _, _ = io.Copy(io.Discard, output) }()
		if _, err := bufio.NewReader(output).ReadString('\n'); err != nil {
			read <- 0
			return
		}
		conn, err := dial(t.Context())
		if err != nil {
			read <- 0
			return
		}
		defer conn.Close()
		// A reader that comes after the command has ended.
		time.Sleep(2 * time.Second)
		n, _ := io.Copy(io.Discard, conn)
		read <- n
	}()
	code, err := p.SignIn(t.Context(), hostworkspace.EngineCommand{
		Harness: "codex", Account: hostworkspace.DefaultAccount, Stdout: stdout,
		Loopback: 1455, Reach: func(d func(context.Context) (net.Conn, error)) { dial = d },
	})
	require.NoError(t, stdout.Close())
	require.NoError(t, err)
	require.Zero(t, code)

	assert.Equal(t, int64(size), <-read)
}
