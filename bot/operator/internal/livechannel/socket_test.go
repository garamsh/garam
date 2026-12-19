package livechannel_test

import (
	"bufio"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
)

// echoSocket is a node API's port proxy that switches an opening handshake to a WebSocket and echoes
// every byte back, as a guest's WebSocket would answer its frames.
func echoSocket(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" || r.Header.Get("Sec-Websocket-Key") == "" {
			http.Error(w, "not a handshake", http.StatusBadRequest)
			return
		}
		conn, rw, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
			"Sec-WebSocket-Accept: accepted-" + r.Header.Get("Sec-Websocket-Key") + "\r\n" +
			"Sec-WebSocket-Protocol: vite-hmr\r\nX-Guest: kept\r\n\r\n")
		_ = rw.Flush()
		_, _ = io.Copy(conn, rw)
	}
}

func TestChannel_CarriesAGuestPortsWebSocketBothWays(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = echoSocket(t)
	peer := h.run()

	input, typing := io.Pipe()
	req, err := http.NewRequest(http.MethodPost, miraMain.URL("ports/5173/socket/hmr", url.Values{"token": {"t"}}).String(), input)
	require.NoError(t, err)
	req.Header.Set("Sec-WebSocket-Key", "k1")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Protocol", "vite-hmr")
	req.Header.Set("Authorization", "Bearer garams-own")
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusOK, resp.StatusCode, "the node switched protocols")
	assert.Equal(t, "accepted-k1", resp.Header.Get("Sec-Websocket-Accept"))
	assert.Equal(t, "vite-hmr", resp.Header.Get("Sec-Websocket-Protocol"))
	assert.Empty(t, resp.Header.Get("X-Guest"), "the 200 carries the handshake's answer alone")
	assert.Equal(t, "sandbox-uid-mira-main", resp.Header.Get(v1alpha2.SandboxHeader))

	output := bufio.NewReader(resp.Body)
	for _, frame := range []string{"first\n", "second\n"} {
		_, err := typing.Write([]byte(frame))
		require.NoError(t, err)
		got, err := output.ReadString('\n')
		require.NoError(t, err)
		assert.Equal(t, frame, got, "each byte the page sends comes back before the next")
	}
	require.NoError(t, typing.Close())
	_, err = output.ReadString('\n')
	assert.ErrorIs(t, err, io.EOF, "the page's end ends the guest's side and the answer")

	calls := h.calls()
	require.Len(t, calls, 1)
	assert.Equal(t, "/v1/namespaces/"+sandboxNS+"/sandboxes/"+h.sandboxName()+"/ports/5173/proxy/hmr", calls[0].URL.Path)
	assert.Equal(t, "token=t", calls[0].URL.RawQuery)
	assert.Equal(t, http.MethodGet, calls[0].Method)
	assert.Equal(t, "Bearer "+nodeToken, calls[0].Header.Get("Authorization"), "garam's credential never reaches the node")
	assert.Equal(t, "HTTP/1.1", calls[0].Proto)
}

func TestChannel_RelaysAHandshakeTheGuestDidNotSwitch(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Sec-WebSocket-Accept", "not switched")
		http.Error(w, "no such port", http.StatusNotFound)
	}
	peer := h.run()

	req, err := http.NewRequest(http.MethodPost, miraMain.URL("ports/9/socket/", nil).String(), http.NoBody)
	require.NoError(t, err)
	req.Header.Set("Sec-WebSocket-Key", "k1")
	resp, err := peer.RoundTrip(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Sec-Websocket-Accept"), "only a switch is answered as a WebSocket's opening")
	assert.Equal(t, "sandbox-uid-mira-main", resp.Header.Get(v1alpha2.SandboxHeader))
}

func TestChannel_NamesTheSandboxOnEveryRelayedAnswer(t *testing.T) {
	h := newHarness(t)
	h.nodeHandler = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ports":[]}`)
	}
	peer := h.run()

	resp := call(t, peer, http.MethodGet, miraMain, "ports", nil, nil)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "sandbox-uid-mira-main", resp.Header.Get(v1alpha2.SandboxHeader))

	other := call(t, peer, http.MethodGet, v1alpha2.Workspace{Bot: "not-applied", Attachment: attachment}, "ports", nil, nil)
	assert.Equal(t, http.StatusNotFound, other.StatusCode)
	assert.Empty(t, other.Header.Get(v1alpha2.SandboxHeader), "the client's own answers name no Sandbox")
}
