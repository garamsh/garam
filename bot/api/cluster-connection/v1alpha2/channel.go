package v1alpha2

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/websocket"
)

// The channel's liveness (CH-4): each side sends an HTTP/2 PING once it has read no frame for
// PingAfter, and ends the channel when the PING is not answered within PingTimeout.
const (
	PingAfter   = 30 * time.Second
	PingTimeout = 15 * time.Second
)

// Peer is the server's end of one open channel: an HTTP/2 client connection whose server is the
// client, the connector. Its RoundTrip sends one call on the channel.
type Peer struct {
	cc   *http2.ClientConn
	conn *endConn
}

// RoundTrip sends req, built from a Workspace's URL, on the channel and answers the client's answer.
// The request's body and the answer's are streamed, both ways at once (CH-2).
func (p *Peer) RoundTrip(req *http.Request) (*http.Response, error) {
	return p.cc.RoundTrip(req)
}

// Done is closed once the channel has ended, by either side or by a lost PING.
func (p *Peer) Done() <-chan struct{} { return p.conn.done }

// Shutdown ends the channel once the calls in flight have ended, sending no new one (CH-3), or at
// ctx's end, closing it then.
func (p *Peer) Shutdown(ctx context.Context) error { return p.cc.Shutdown(ctx) }

// Close ends the channel now, and every call in flight with it.
func (p *Peer) Close() error { return p.cc.Close() }

// Accept answers r, the client's WebSocket opening handshake (CH-1), and runs serve with the open
// channel's Peer; it returns once serve has returned and the channel is closed. The caller has
// authenticated r (AUTH-1, AUTH-2) before. A request that is not a WebSocket opening handshake over
// HTTP/1.1 naming Subprotocol is refused and serve is not run.
func Accept(w http.ResponseWriter, r *http.Request, serve func(*Peer)) {
	if r.ProtoMajor != 1 {
		http.Error(w, "the channel is opened over HTTP/1.1", http.StatusHTTPVersionNotSupported)
		return
	}
	if _, ok := w.(http.Hijacker); !ok {
		http.Error(w, "the channel cannot be opened here", http.StatusInternalServerError)
		return
	}
	if !offers(r.Header.Get("Sec-WebSocket-Protocol"), Subprotocol) {
		http.Error(w, "the channel's subprotocol is "+Subprotocol, http.StatusBadRequest)
		return
	}
	websocket.Server{
		Handshake: func(config *websocket.Config, _ *http.Request) error {
			// No Origin is read: the client is a program, not a page, and r is authenticated.
			config.Protocol = []string{Subprotocol}
			return nil
		},
		Handler: func(ws *websocket.Conn) {
			ws.PayloadType = websocket.BinaryFrame
			peer, err := open(ws)
			if err != nil {
				_ = ws.Close()
				return
			}
			defer func() { _ = peer.Close() }()
			serve(peer)
		},
	}.ServeHTTP(w, r)
}

// offers answers whether a Sec-WebSocket-Protocol header names protocol.
func offers(header, protocol string) bool {
	return slices.ContainsFunc(strings.Split(header, ","), func(offered string) bool {
		return strings.TrimSpace(offered) == protocol
	})
}

// open starts HTTP/2 with prior knowledge on conn, the server as its client (CH-2).
func open(conn net.Conn) (*Peer, error) {
	end := &endConn{Conn: conn, done: make(chan struct{})}
	transport := &http2.Transport{ReadIdleTimeout: PingAfter, PingTimeout: PingTimeout}
	cc, err := transport.NewClientConn(end)
	if err != nil {
		_ = end.Close()
		return nil, err
	}
	return &Peer{cc: cc, conn: end}, nil
}

// endConn is the channel's byte stream, which closes done once it is closed: HTTP/2 closes it when
// the channel ends for any reason.
type endConn struct {
	net.Conn
	once sync.Once
	done chan struct{}
}

func (c *endConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { close(c.done) })
	return err
}
