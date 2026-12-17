package livechannel

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	v1alpha2 "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha2"
)

// errRefused is a channel garam answered 401: the token is dropped and the channel opened once more
// under a fresh one (AUTH-3).
var errRefused = errors.New("garam refused the channel's token")

// throttled is a channel garam answered 429: it is opened again no sooner than wait (T-6).
type throttled struct {
	wait time.Duration
}

func (t throttled) Error() string { return fmt.Sprintf("garam throttled the channel for %v", t.wait) }

// retryAfter reads a Retry-After in seconds, at most 60 seconds (T-6); one it cannot read is none.
func retryAfter(header string) throttled {
	seconds, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || seconds < 0 {
		return throttled{}
	}
	return throttled{wait: min(time.Duration(seconds)*time.Second, maxBackoff)}
}

// handshakeTimeout bounds the opening handshake, TLS included.
const handshakeTimeout = 30 * time.Second

// Dialer opens the channel's byte stream: the WebSocket opening handshake at the base URL's channel
// path with the bearer token, over the proxy and TLS the connector reaches garam with (CH-1).
type Dialer struct {
	// BaseURL is garam's base URL, with no trailing slash.
	BaseURL string
	// TLS verifies garam against the configured root alone (T-2).
	TLS *tls.Config
	// Proxy is the proxy the connector reaches garam through; nil is none.
	Proxy func(*http.Request) (*url.URL, error)
}

// Dial opens the channel's byte stream under token.
func (d Dialer) Dial(ctx context.Context, token string) (net.Conn, error) {
	target, err := url.Parse(strings.TrimRight(d.BaseURL, "/") + v1alpha2.ChannelPath)
	if err != nil {
		return nil, fmt.Errorf("the channel's URL: %w", err)
	}
	switch target.Scheme {
	case "https":
		target.Scheme = "wss"
	default:
		return nil, fmt.Errorf("the channel is opened over HTTPS, not %s", target.Scheme)
	}
	// The handshake is HTTP/1.1's (CH-1). d.TLS is the garam transport's, which net/http gives h2
	// once used, and garam's listener would take h2 and never see the handshake.
	tlsConfig := &tls.Config{}
	if d.TLS != nil {
		tlsConfig = d.TLS.Clone()
	}
	tlsConfig.NextProtos = []string{"http/1.1"}
	dialer := websocket.Dialer{
		Proxy:            d.Proxy,
		TLSClientConfig:  tlsConfig,
		HandshakeTimeout: handshakeTimeout,
		Subprotocols:     []string{v1alpha2.Subprotocol},
	}
	header := http.Header{"Authorization": {"Bearer " + token}}
	ws, resp, err := dialer.DialContext(ctx, target.String(), header)
	if resp != nil && resp.Body != nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		_ = resp.Body.Close()
	}
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return nil, errRefused
		}
		if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
			return nil, retryAfter(resp.Header.Get("Retry-After"))
		}
		if resp != nil {
			return nil, fmt.Errorf("garam answered the channel %d", resp.StatusCode)
		}
		return nil, err
	}
	if ws.Subprotocol() != v1alpha2.Subprotocol {
		_ = ws.Close()
		return nil, fmt.Errorf("garam opened the channel with subprotocol %q", ws.Subprotocol())
	}
	return &wsConn{ws: ws}, nil
}

// wsConn is a WebSocket as the byte stream HTTP/2 runs on: each write one binary message, and reads
// the messages' payloads in order (CH-2). A text message ends the stream.
type wsConn struct {
	ws *websocket.Conn
	// reader is the message being read; mu keeps two reads from sharing it.
	mu     sync.Mutex
	reader io.Reader
}

func (c *wsConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if c.reader == nil {
			kind, reader, err := c.ws.NextReader()
			if err != nil {
				return 0, err
			}
			if kind != websocket.BinaryMessage {
				return 0, errors.New("the channel carried a text message")
			}
			c.reader = reader
		}
		n, err := c.reader.Read(p)
		if errors.Is(err, io.EOF) {
			c.reader = nil
			if n == 0 {
				continue
			}
			return n, nil
		}
		return n, err
	}
}

func (c *wsConn) Write(p []byte) (int, error) {
	if err := c.ws.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *wsConn) Close() error                       { return c.ws.Close() }
func (c *wsConn) LocalAddr() net.Addr                { return c.ws.LocalAddr() }
func (c *wsConn) RemoteAddr() net.Addr               { return c.ws.RemoteAddr() }
func (c *wsConn) SetReadDeadline(t time.Time) error  { return c.ws.SetReadDeadline(t) }
func (c *wsConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }

func (c *wsConn) SetDeadline(t time.Time) error {
	return errors.Join(c.ws.SetReadDeadline(t), c.ws.SetWriteDeadline(t))
}
