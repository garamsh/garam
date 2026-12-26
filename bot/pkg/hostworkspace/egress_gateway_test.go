package hostworkspace

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

// fakeGateway serves a Bot's two sockets as sluice does: CONNECT on the proxy socket, answered 200
// and then echoing, or 403 for refused; and plain HTTP on the LLM socket, answering the path.
func fakeGateway(t *testing.T, dir, bot string, refused string) chan string {
	t.Helper()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	connects := make(chan string, 8)
	proxy, err := net.Listen("unix", egresssocket.Proxy(dir, bot))
	require.NoError(t, err)
	t.Cleanup(func() { _ = proxy.Close() })
	go func() {
		for {
			conn, err := proxy.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				req, err := http.ReadRequest(reader)
				if err != nil {
					return
				}
				connects <- req.Method + " " + req.Host
				if req.Host == refused {
					_, _ = io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\n\r\n")
					return
				}
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
				_, _ = io.Copy(conn, reader)
			}()
		}
	}()
	llm, err := net.Listen("unix", egresssocket.LLM(dir, bot))
	require.NoError(t, err)
	t.Cleanup(func() { _ = llm.Close() })
	go func() {
		_ = http.Serve(llm, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "llm "+bot+" "+r.Host+" "+r.URL.Path)
		}))
	}()

	return connects
}

func TestEgressProxy_SendsWhatTheGatewayServesThroughTheBotsSocket(t *testing.T) {
	dir := gatewayDir(t)
	connects := fakeGateway(t, dir, "bot-a", "refused.example.com:443")
	require.NoError(t, egresssocket.WriteHosts(dir, "bot-a", []string{"api.example.com", "refused.example.com", "*.models.example.com:8443"}))
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "bot-a"}
	e := &egressProxy{rules: rules, log: slog.New(slog.DiscardHandler)}

	conn, err := e.dial(context.Background(), "tcp", "API.example.com.:443")
	require.NoError(t, err)
	assert.Equal(t, "CONNECT api.example.com:443", <-connects)
	_, err = conn.Write([]byte("ping"))
	require.NoError(t, err)
	got := make([]byte, 4)
	_, err = io.ReadFull(conn, got)
	require.NoError(t, err)
	assert.Equal(t, "ping", string(got))
	require.NoError(t, conn.Close())

	_, err = e.dial(context.Background(), "tcp", "refused.example.com:443")
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, "CONNECT refused.example.com:443", <-connects)

	conn, err = e.dial(context.Background(), "tcp", "x.models.example.com:8443")
	require.NoError(t, err)
	assert.Equal(t, "CONNECT x.models.example.com:8443", <-connects)
	require.NoError(t, conn.Close())
	_, err = e.dial(context.Background(), "tcp", "203.0.113.9:443")
	require.ErrorIs(t, err, errRefused, "a destination the gateway does not serve never reaches it")
	assert.Empty(t, connects)
}

func TestEgressProxy_SendsALoginHostTheGatewayServesThroughTheGateway(t *testing.T) {
	dir := gatewayDir(t)
	connects := fakeGateway(t, dir, "bot-a", "")
	require.NoError(t, egresssocket.WriteHosts(dir, "bot-a", []string{"auth.example.com"}))
	rules := newEgressRules(nil, false)
	rules.login = []string{"auth.example.com", "api.example.com"}
	rules.gateway = &gatewayRoute{dir: dir, bot: "bot-a"}
	e := &egressProxy{rules: rules, log: slog.New(slog.DiscardHandler)}

	conn, err := e.dial(context.Background(), "tcp", "auth.example.com:443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Equal(t, "CONNECT auth.example.com:443", <-connects,
		"a secret the owner bound for the host is put in whatever the login list says")

	_, err = e.dial(context.Background(), "tcp", "127.0.0.1:443")
	require.ErrorIs(t, err, errRefused)
	assert.Empty(t, connects, "a login host the gateway does not serve is tunnelled by the proxy itself")
}

func TestEgressProxy_ForwardsTheLLMHostToTheBotsLLMSocket(t *testing.T) {
	dir := gatewayDir(t)
	fakeGateway(t, dir, "bot-a", "")
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "bot-a"}
	sock := filepath.Join(dir, "egress.sock")
	e, err := startEgress(sock, rules, slog.New(slog.DiscardHandler), hostnet.Net{})
	require.NoError(t, err)
	t.Cleanup(e.close)

	client := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy"}),
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	resp, err := client.Get("http://egress/llm/key/v1/messages")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, "llm bot-a egress /llm/key/v1/messages", string(body))
}

// TestEgressProxy_ABotWhoseLLMSocketIsALinkReachesThatListenerAlone holds that a Bot whose LLM socket
// is a link to another's has that Bot's model listener as it is then, and no destination of that Bot's.
func TestEgressProxy_ABotWhoseLLMSocketIsALinkReachesThatListenerAlone(t *testing.T) {
	dir := gatewayDir(t)
	owners := fakeGateway(t, dir, "owner", "")
	require.NoError(t, egresssocket.WriteHosts(dir, "owner", []string{"203.0.113.7"}))
	link := egresssocket.LLM(dir, "errand")
	require.NoError(t, os.Symlink(filepath.Base(egresssocket.LLM(dir, "owner")), link))
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "errand"}
	sock := filepath.Join(dir, "egress.sock")
	e, err := startEgress(sock, rules, slog.New(slog.DiscardHandler), hostnet.Net{})
	require.NoError(t, err)
	t.Cleanup(e.close)
	client := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy"}),
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	ask := func() (int, string) {
		resp, err := client.Get("http://egress/llm/key/v1/messages")
		require.NoError(t, err)
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)

		return resp.StatusCode, string(body)
	}

	_, said := ask()
	assert.Equal(t, "llm owner egress /llm/key/v1/messages", said)
	_, err = e.dial(context.Background(), "tcp", "203.0.113.7:443")
	require.ErrorIs(t, err, errRefused)
	assert.Empty(t, owners)

	require.NoError(t, os.Remove(link))
	code, _ := ask()
	assert.GreaterOrEqual(t, code, http.StatusBadRequest, "with no socket there is no way round it")
}

func TestDestinationMatches(t *testing.T) {
	assert.True(t, destinationMatches("api.example.com", "api.example.com", 443))
	assert.False(t, destinationMatches("api.example.com", "api.example.com", 80))
	assert.True(t, destinationMatches("api.example.com:80", "api.example.com", 80))
	assert.True(t, destinationMatches("*.example.com", "a.example.com", 443))
	assert.False(t, destinationMatches("*.example.com", "example.com", 443))
	assert.False(t, destinationMatches("api.example.com:x", "api.example.com", 443))
}

// gatewayDir is a folder of a path short enough for a socket's, which t.TempDir's may not be.
func gatewayDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "eg")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// TestEgressProxy_ReachesItsOwnBotsSocketsAlone holds that a workspace's proxy reaches the gateway
// through its own Bot's proxy and LLM sockets only: a destination the gateway serves for another
// Bot alone is no destination of this one's, and the LLM host is the Bot's own listener (bot ADR
// 0096 decision 5).
func TestEgressProxy_ReachesItsOwnBotsSocketsAlone(t *testing.T) {
	dir := gatewayDir(t)
	alpha := fakeGateway(t, dir, "alpha", "")
	beta := fakeGateway(t, dir, "beta", "")
	require.NoError(t, egresssocket.WriteHosts(dir, "alpha", []string{"alpha.example.com"}))
	// beta's destination is an address, so that its refusal reads no resolver.
	require.NoError(t, egresssocket.WriteHosts(dir, "beta", []string{"203.0.113.7"}))
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "alpha"}
	sock := filepath.Join(dir, "egress.sock")
	e, err := startEgress(sock, rules, slog.New(slog.DiscardHandler), hostnet.Net{})
	require.NoError(t, err)
	t.Cleanup(e.close)

	conn, err := e.dial(context.Background(), "tcp", "alpha.example.com:443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Equal(t, "CONNECT alpha.example.com:443", <-alpha)
	_, err = e.dial(context.Background(), "tcp", "203.0.113.7:443")
	require.ErrorIs(t, err, errRefused, "a destination the gateway serves for another Bot alone")

	client := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy"}),
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	resp, err := client.Get("http://egress/llm/key/v1/messages")
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, "llm alpha egress /llm/key/v1/messages", string(body), "the LLM host is alpha's own listener")
	assert.Empty(t, beta, "beta's proxy socket is never connected to")
	assert.Empty(t, alpha)
}

// TestEgressProxy_ReachesTheGatewayStartedAgain holds that a workspace's proxy reaches the gateway's
// new sockets for its Bot once the gateway is started again, which makes its keys anew: the proxy
// keeps no connection to the old one and names the Bot's sockets by their paths at each dial.
func TestEgressProxy_ReachesTheGatewayStartedAgain(t *testing.T) {
	dir := gatewayDir(t)
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
	require.NoError(t, egresssocket.WriteHosts(dir, "alpha", []string{"alpha.example.com"}))
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: dir, bot: "alpha"}
	e := &egressProxy{rules: rules, log: slog.New(slog.DiscardHandler)}

	first := connectListener(t, egresssocket.Proxy(dir, "alpha"), "first")
	conn, err := e.dial(context.Background(), "tcp", "alpha.example.com:443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Equal(t, "first", <-first.connects)

	first.stop()
	_, err = e.dial(context.Background(), "tcp", "alpha.example.com:443")
	require.Error(t, err, "the gateway is down")

	again := connectListener(t, egresssocket.Proxy(dir, "alpha"), "again")
	conn, err = e.dial(context.Background(), "tcp", "alpha.example.com:443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Equal(t, "again", <-again.connects)
}

// gatewayRun is one run of a stand-in for the gateway's proxy socket: it answers each CONNECT 200
// and records the run's name for it.
type gatewayRun struct {
	connects chan string
	stop     func()
}

// connectListener serves a stand-in proxy socket named name at path, removing a socket left there
// by a run that stopped, as sluice does when it starts.
func connectListener(t *testing.T, path, name string) gatewayRun {
	t.Helper()
	_ = os.Remove(path)
	l, err := net.Listen("unix", path)
	require.NoError(t, err)
	run := gatewayRun{connects: make(chan string, 4), stop: func() { _ = l.Close() }}
	t.Cleanup(run.stop)
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
					return
				}
				run.connects <- name
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\n\r\n")
			}()
		}
	}()

	return run
}

// The desktop has a new release of the gateway take the place of the one before by the link alone, so
// the next request goes to it, and no connection is left that would keep the one before running.
func TestEgressProxy_FollowsTheGatewayInUseWithItsNextRequest(t *testing.T) {
	home := gatewayDir(t)
	var open atomic.Int32
	link := egresssocket.Sockets(home)
	use := func(name string) {
		require.NoError(t, os.RemoveAll(link))
		require.NoError(t, os.Symlink(filepath.Join(name, "sock"), link))
	}
	for _, name := range []string{"one", "two"} {
		require.NoError(t, os.MkdirAll(egresssocket.Sockets(filepath.Join(home, name)), 0o700))
		llm, err := net.Listen("unix", egresssocket.LLM(filepath.Join(home, name), "bot-a"))
		require.NoError(t, err)
		srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, name) }),
			ConnState: func(_ net.Conn, s http.ConnState) {
				switch s {
				case http.StateNew:
					open.Add(1)
				case http.StateClosed:
					open.Add(-1)
				}
			}}
		go func() { _ = srv.Serve(llm) }()
		t.Cleanup(func() { _ = srv.Close() })
	}
	rules := newEgressRules(nil, false)
	rules.gateway = &gatewayRoute{dir: home, bot: "bot-a"}
	socket := filepath.Join(home, "p")
	e, err := startEgress(socket, rules, slog.New(slog.DiscardHandler), hostnet.Net{})
	require.NoError(t, err)
	t.Cleanup(e.close)
	client := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy"}),
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		},
	}}
	for _, name := range []string{"one", "two"} {
		use(name)
		got, err := client.Get("http://" + egresssocket.LLMHost + "/llm/key/")
		require.NoError(t, err)
		said, err := io.ReadAll(got.Body)
		require.NoError(t, err)
		require.NoError(t, got.Body.Close())
		assert.Equal(t, name, string(said))
		require.Eventually(t, func() bool { return open.Load() == 0 }, 10*time.Second, 10*time.Millisecond)
	}
}
