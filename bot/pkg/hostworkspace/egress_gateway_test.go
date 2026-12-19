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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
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
			_, _ = io.WriteString(w, "llm "+r.Host+" "+r.URL.Path)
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
	e, err := startEgress(sock, rules, slog.New(slog.DiscardHandler))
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
	assert.Equal(t, "llm egress /llm/key/v1/messages", string(body))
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
