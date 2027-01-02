package hostworkspace

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

const githubBot = "0000-bot"

// gated is an egress proxy that holds its connections to GitHub to the turn folder of githubBot, over a
// network that answers every name with a public address and connects to a pipe.
type gated struct {
	provider *Provider
	socket   string
	dir      string
	// servers are the far ends of the connections the proxy dialed, and reached whether the task "one" had
	// reached GitHub when each was dialed.
	servers chan net.Conn
	reached chan bool
	dials   atomic.Int32
}

// ofABrowser makes the gated proxy a browser's.
func ofABrowser(r *egressRules) { r.browser = true }

func newGated(t *testing.T, as ...func(*egressRules)) *gated {
	t.Helper()
	state, err := os.MkdirTemp("/tmp", "gh")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(state) })
	g := &gated{
		provider: &Provider{cfg: Config{StateDir: state}}, socket: filepath.Join(state, "e.sock"),
		dir: TurnDir(state, githubBot), servers: make(chan net.Conn, 8), reached: make(chan bool, 8),
	}
	rules := egressRules{public: true, turns: g.dir}
	for _, set := range as {
		set(&rules)
	}
	e, err := startEgress(g.socket, rules, slog.New(slog.DiscardHandler), hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(context.Context, netip.AddrPort) (net.Conn, error) {
			g.dials.Add(1)
			reached, _ := g.provider.ReachedGitHub(githubBot, "one")
			g.reached <- reached
			near, far := net.Pipe()
			g.servers <- far
			return near, nil
		},
	})
	require.NoError(t, err)
	t.Cleanup(e.close)

	return g
}

func (g *gated) begin(t *testing.T, task string, refuse bool) {
	t.Helper()
	require.NoError(t, g.provider.BeginTurn(t.Context(), githubBot, task, refuse))
}

func (g *gated) has(t *testing.T, task string) bool {
	t.Helper()
	reached, err := g.provider.ReachedGitHub(githubBot, task)
	require.NoError(t, err)

	return reached
}

// send sends request to the proxy and answers its connection and the status it was answered with.
func (g *gated) send(t *testing.T, request string) (net.Conn, *bufio.Reader, int) {
	t.Helper()
	var d net.Dialer
	conn, err := d.DialContext(t.Context(), "unix", g.socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err = conn.Write([]byte(request))
	require.NoError(t, err)
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
	require.NoError(t, err)

	return conn, reader, resp.StatusCode
}

func (g *gated) connect(t *testing.T, address string) (net.Conn, *bufio.Reader, int) {
	t.Helper()

	return g.send(t, "CONNECT "+address+" HTTP/1.1\r\nHost: "+address+"\r\n\r\n")
}

func TestToGitHub(t *testing.T) {
	for host, want := range map[string]bool{
		"github.com": true, "GitHub.com.": true, "api.github.com": true, "gist.github.com": true,
		"codeload.github.com": true, "ssh.github.com": true, "raw.githubusercontent.com": true,
		"someone.github.io": true, "140.82.112.3": true, "::ffff:140.82.112.3": true, "2606:50c0::1": true,
		"2354212867": true, "0x8c527003": true, "140.82.28675": true,
		"uploads.github.com": true, "npm.pkg.github.com": true, "ghcr.io": true, "api.githubcopilot.com": true,
		// Names with a character outside ASCII.
		"someone.\uff47ithub.io": true, "github\uff0ecom": true,
		"example.com": false, "notgithub.com": false, "github.com.example.com": false, "127.0.0.1": false,
		"10.0.0.1": false, "192.168.1.2": false, "::1": false,
	} {
		assert.Equal(t, want, toGitHub(host), host)
	}
}

// TestGitHubGate_RecordsBeforeTheFirstByte holds that the record is on disk when the connection is dialed,
// that it is of the task that runs, and that it outlives the provider that was told of it.
func TestGitHubGate_RecordsBeforeTheFirstByte(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)

	_, _, status := g.connect(t, "example.com:443")
	require.Equal(t, http.StatusOK, status)
	assert.False(t, <-g.reached)
	assert.False(t, g.has(t, "one"))

	_, _, status = g.connect(t, "api.github.com:443")
	require.Equal(t, http.StatusOK, status)
	assert.True(t, <-g.reached, "recorded before the dial")
	assert.False(t, g.has(t, "two"))

	again := &Provider{cfg: g.provider.cfg}
	reached, err := again.ReachedGitHub(githubBot, "one")
	require.NoError(t, err)
	assert.True(t, reached)
}

func TestGitHubGate_RecordsAConnectionByAddressAndAPlainRequest(t *testing.T) {
	for name, request := range map[string]string{
		"an address":      "CONNECT 140.82.112.3:443 HTTP/1.1\r\nHost: 140.82.112.3:443\r\n\r\n",
		"a plain request": "GET http://github.com/ HTTP/1.1\r\nHost: github.com\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			g := newGated(t)
			g.begin(t, "one", false)
			var d net.Dialer
			conn, err := d.DialContext(t.Context(), "unix", g.socket)
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()
			_, err = conn.Write([]byte(request))
			require.NoError(t, err)
			select {
			case reached := <-g.reached:
				assert.True(t, reached)
			case <-time.After(10 * time.Second):
				t.Fatal("nothing was dialed")
			}
		})
	}
}

// TestGitHubGate_Refuses holds that a task kept from GitHub, and one whose reaching it cannot be kept, open no
// connection to it.
func TestGitHubGate_Refuses(t *testing.T) {
	for name, set := range map[string]func(t *testing.T, g *gated){
		"a task kept from GitHub": func(t *testing.T, g *gated) { g.begin(t, "one", true) },
		"a record that cannot be kept": func(t *testing.T, g *gated) {
			g.begin(t, "one", false)
			require.NoError(t, os.WriteFile(filepath.Join(g.dir, reachedFolder), nil, 0o600))
		},
		"a turn that cannot be read": func(t *testing.T, g *gated) {
			require.NoError(t, os.MkdirAll(filepath.Join(g.dir, turnFile), 0o700))
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGated(t)
			set(t, g)
			for _, request := range []string{
				"CONNECT github.com:443 HTTP/1.1\r\nHost: github.com:443\r\n\r\n",
				"GET http://github.com/ HTTP/1.1\r\nHost: github.com\r\n\r\n",
			} {
				_, _, status := g.send(t, request)
				assert.Equal(t, http.StatusForbidden, status)
			}
			assert.Zero(t, g.dials.Load())
		})
	}
}

// TestGitHubGate_NoByteOfALaterTaskPasses holds that a connection opened for one task carries nothing once
// another is the Bot's, either way, and that one the same task runs again over goes on.
func TestGitHubGate_NoByteOfALaterTaskPasses(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)
	open := func() (net.Conn, *bufio.Reader, net.Conn) {
		client, reader, status := g.connect(t, "github.com:443")
		require.Equal(t, http.StatusOK, status)
		server := <-g.servers
		require.NoError(t, server.SetDeadline(time.Now().Add(10*time.Second)))
		return client, reader, server
	}
	fromServer, serverReader, server := open()
	toServer, _, other := open()

	g.begin(t, "one", false)
	go func() { _, _ = server.Write([]byte("a")) }()
	got, err := serverReader.ReadByte()
	require.NoError(t, err)
	assert.Equal(t, byte('a'), got)

	g.begin(t, "two", false)
	go func() { _, _ = server.Write([]byte("b")) }()
	_, err = serverReader.ReadByte()
	assert.ErrorIs(t, err, io.EOF, "the server's byte")
	_, err = toServer.Write([]byte("c"))
	require.NoError(t, err)
	n, err := other.Read(make([]byte, 1))
	assert.Zero(t, n, "the client's byte")
	assert.ErrorIs(t, err, io.EOF)
	_ = fromServer
}

// A connection that no task's turn covers would be recorded for none.
func TestGitHubGate_RefusesWhereNoTaskHasATurn(t *testing.T) {
	g := newGated(t)

	_, _, status := g.connect(t, "api.github.com:443")

	assert.Equal(t, http.StatusForbidden, status)
	assert.Zero(t, g.dials.Load())
}

func TestEndTurn_ClosesGitHubUntilAnotherTaskBegins(t *testing.T) {
	g := newGated(t)
	g.begin(t, "one", false)
	conn, _, status := g.connect(t, "api.github.com:443")
	require.Equal(t, http.StatusOK, status)
	far := <-g.servers

	require.NoError(t, g.provider.EndTurn(t.Context(), githubBot, "another"))
	_, _, status = g.connect(t, "api.github.com:443")
	require.Equal(t, http.StatusOK, status, "the end of a task that has no turn")

	require.NoError(t, g.provider.EndTurn(t.Context(), githubBot, "one"))
	_, err := conn.Write([]byte("late"))
	require.NoError(t, err)
	n, err := far.Read(make([]byte, 4))
	assert.Zero(t, n)
	assert.ErrorIs(t, err, io.EOF)
	_, _, status = g.connect(t, "api.github.com:443")
	assert.Equal(t, http.StatusForbidden, status)

	g.begin(t, "two", false)
	_, _, status = g.connect(t, "api.github.com:443")
	assert.Equal(t, http.StatusOK, status)
}

// A browser between tasks is the person's who takes it over, and no task's.
func TestGitHubGate_ABrowserPassesBetweenTasksAndNotInARefusedOne(t *testing.T) {
	g := newGated(t, ofABrowser)
	open := func(wantStatus int, why string) (net.Conn, net.Conn) {
		conn, _, status := g.connect(t, "github.com:443")
		require.Equal(t, wantStatus, status, why)
		if status != http.StatusOK {
			return conn, nil
		}
		<-g.reached
		return conn, <-g.servers
	}
	cut := func(conn, far net.Conn) {
		_, err := conn.Write([]byte("late"))
		require.NoError(t, err)
		require.NoError(t, far.SetDeadline(time.Now().Add(10*time.Second)))
		n, err := far.Read(make([]byte, 4))
		assert.Zero(t, n)
		assert.ErrorIs(t, err, io.EOF)
	}

	first, firstFar := open(http.StatusOK, "before the first task")
	g.begin(t, "one", true)
	cut(first, firstFar)
	open(http.StatusForbidden, "while a task kept from GitHub runs")

	require.NoError(t, g.provider.EndTurn(t.Context(), githubBot, "one"))
	between, betweenFar := open(http.StatusOK, "after that task")
	assert.False(t, g.has(t, "one"), "no task reached it")
	g.begin(t, "two", false)
	cut(between, betweenFar)
	open(http.StatusOK, "while an ordinary task runs")
	assert.True(t, g.has(t, "two"))
}

func TestTurnTask(t *testing.T) {
	g := newGated(t)
	task := func() string {
		got, err := g.provider.TurnTask(githubBot)
		require.NoError(t, err)
		return got
	}
	assert.Empty(t, task())
	g.begin(t, "one", true)
	assert.Equal(t, "one", task())
	require.NoError(t, g.provider.EndTurn(t.Context(), githubBot, "one"))
	assert.Empty(t, task())
}

// TestBeginTurn_ARunnerThatHoldsNoTurns holds that beside a runner that has not said it holds turns, a task to
// be kept from GitHub does not begin, and any other is recorded as having reached it first.
func TestBeginTurn_ARunnerThatHoldsNoTurns(t *testing.T) {
	g := newGated(t)
	run := &process{done: make(chan struct{}), runner: &runnerClient{}, bot: githubBot}
	g.provider.live = map[v1alpha1.Name]*process{"one": run}

	require.Error(t, g.provider.BeginTurn(t.Context(), githubBot, "one", true))
	assert.False(t, g.has(t, "one"))
	require.NoError(t, g.provider.BeginTurn(t.Context(), "another-bot", "one", true))
	g.begin(t, "one", false)
	assert.True(t, g.has(t, "one"))

	run.made.Turns = true
	g.begin(t, "two", true)
	g.begin(t, "three", false)
	assert.False(t, g.has(t, "three"))
}
