package v1alpha2_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
)

// accepting is a server whose channel route accepts with Accept and hands out each Peer.
func accepting(t *testing.T) (*httptest.Server, chan *v1alpha2.Peer) {
	t.Helper()
	peers := make(chan *v1alpha2.Peer, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v1alpha2.Accept(w, r, func(peer *v1alpha2.Peer) {
			peers <- peer
			<-peer.Done()
		})
	}))
	t.Cleanup(server.Close)
	return server, peers
}

// connect opens the channel to server as a client, with protocol, and serves handler on it.
func connect(t *testing.T, server *httptest.Server, protocol string, handler http.Handler) (*websocket.Conn, error) {
	t.Helper()
	config, err := websocket.NewConfig("ws"+strings.TrimPrefix(server.URL, "http")+v1alpha2.ChannelPath, server.URL)
	require.NoError(t, err)
	config.Protocol = []string{protocol}
	ws, err := websocket.DialConfig(config)
	if err != nil {
		return nil, err
	}
	ws.PayloadType = websocket.BinaryFrame
	go serveHTTP2(ws, handler)
	return ws, nil
}

// serveHTTP2 runs HTTP/2 with prior knowledge on conn, the client's end of the channel, until conn closes.
func serveHTTP2(conn net.Conn, handler http.Handler) {
	one := &oneConn{conn: conn, accepted: make(chan net.Conn, 1), closed: make(chan struct{})}
	one.accepted <- conn
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{Handler: handler, Protocols: protocols}
	_ = server.Serve(one)
}

// oneConn is the listener of a single connection, which ends with the connection.
type oneConn struct {
	conn     net.Conn
	accepted chan net.Conn
	closed   chan struct{}
	once     sync.Once
}

func (o *oneConn) Accept() (net.Conn, error) {
	select {
	case conn := <-o.accepted:
		return notifyingConn{Conn: conn, listener: o}, nil
	case <-o.closed:
		return nil, net.ErrClosed
	}
}

func (o *oneConn) Close() error {
	o.once.Do(func() { close(o.closed) })
	return o.conn.Close()
}

func (o *oneConn) Addr() net.Addr { return o.conn.LocalAddr() }

// notifyingConn ends its listener when it is closed.
type notifyingConn struct {
	net.Conn
	listener *oneConn
}

func (c notifyingConn) Close() error { return c.listener.Close() }

func TestAccept_CarriesACallToTheClientAndEndsWithIt(t *testing.T) {
	server, peers := accepting(t)
	ws, err := connect(t, server, v1alpha2.Subprotocol, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
	}))
	require.NoError(t, err)
	peer := <-peers

	req, err := http.NewRequest(http.MethodGet, v1alpha2.Workspace{Bot: "mira", Attachment: "main"}.
		URL("files", url.Values{"path": {"/home"}}).String(), nil)
	require.NoError(t, err)
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "GET /v1alpha2/bots/mira/workspaces/main/files?path=%2Fhome", string(body))

	require.NoError(t, ws.Close())
	select {
	case <-peer.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the peer did not end with the client's end of the channel")
	}
}

func TestAccept_KeepsTheChannelPastTheListenersReadTimeout(t *testing.T) {
	peers := make(chan *v1alpha2.Peer, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v1alpha2.Accept(w, r, func(peer *v1alpha2.Peer) {
			peers <- peer
			<-peer.Done()
		})
	}))
	server.Config.ReadTimeout = 50 * time.Millisecond
	server.Config.WriteTimeout = 50 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)
	_, err := connect(t, server, v1alpha2.Subprotocol, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "still open")
	}))
	require.NoError(t, err)
	peer := <-peers

	time.Sleep(200 * time.Millisecond)
	req, err := http.NewRequest(http.MethodPost, v1alpha2.Workspace{Bot: "mira", Attachment: "main"}.URL("wake", nil).String(), nil)
	require.NoError(t, err)
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err, "a call after the listener's timeouts still reaches the client")
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, "still open", string(body))
}

func TestAccept_RefusesAHandshakeThatDoesNotNameTheSubprotocol(t *testing.T) {
	server, peers := accepting(t)
	_, err := connect(t, server, "chat", http.NotFoundHandler())
	assert.Error(t, err)
	select {
	case <-peers:
		t.Fatal("a channel was opened without the subprotocol")
	default:
	}
}

func TestCalls_MapEachRouteToItsNodeAPICallAndQuery(t *testing.T) {
	mux := http.NewServeMux()
	got := map[string]string{}
	for _, call := range v1alpha2.Calls() {
		mux.HandleFunc(call.Route(), func(_ http.ResponseWriter, r *http.Request) {
			got["suffix"] = call.NodeSuffixOf(r)
			got["query"] = call.NodeQuery(r).Encode()
			got["bot"] = v1alpha2.WorkspaceOf(r).Bot
		})
	}
	for _, tc := range []struct{ method, suffix, query, wantSuffix, wantQuery string }{
		{http.MethodGet, "file", "path=%2Fa&other=1", "file", "path=%2Fa"},
		{http.MethodPut, "file", "path=%2Fa&owner=1%3A1", "file", "owner=1%3A1&path=%2Fa"},
		{http.MethodGet, "files/search", "path=%2F&pattern=%2A.go", "files/search", "path=%2F&pattern=%2A.go"},
		{http.MethodDelete, "ports/8080", "x=1", "ports/8080", ""},
		{http.MethodPost, "ports/8080/proxy/a/b", "x=1", "ports/8080/proxy/a/b", "x=1"},
		{http.MethodPost, "ports/8080/socket/a/b", "x=1", "ports/8080/proxy/a/b", "x=1"},
		{http.MethodPost, "terminal", "path=%2F&container=tools", "terminal", "container=tools"},
		{http.MethodGet, "files", "path=%2F&container=tools", "files", "container=tools&path=%2F"},
		{http.MethodDelete, "file", "path=%2Fa&container=tools", "file", "container=tools&path=%2Fa"},
		{http.MethodGet, "ports", "container=tools", "ports", ""},
	} {
		clear(got)
		u := v1alpha2.Workspace{Bot: "mira", Attachment: "main"}.URL(tc.suffix, nil)
		u.RawQuery = tc.query
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, u.String(), nil))
		assert.Equal(t, tc.wantSuffix, got["suffix"], tc.method+" "+tc.suffix)
		assert.Equal(t, tc.wantQuery, got["query"], tc.method+" "+tc.suffix)
		assert.Equal(t, "mira", got["bot"])
	}
}

func TestWorkspace_ValidTakesIdentifiersAlone(t *testing.T) {
	assert.True(t, v1alpha2.Workspace{Bot: "bot-mira", Attachment: "main"}.Valid())
	for _, w := range []v1alpha2.Workspace{{Bot: "", Attachment: "main"}, {Bot: "Mira", Attachment: "main"},
		{Bot: "mira", Attachment: "a/b"}, {Bot: "mira", Attachment: ".."}} {
		assert.False(t, w.Valid(), "%+v", w)
	}
}
