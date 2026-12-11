package mcp

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

var (
	errOtherOrigin = errors.New("the request leaves the connector's origin")
	errTooLarge    = errors.New("the answer passed the bytes the hub reads")
	errRedirects   = errors.New("too many redirects")
)

// carrier carries one session's requests to a connector's server. It
// adds the token to a request for the server's own origin and sends
// nothing elsewhere, notes a token the server refused, and counts the
// bytes read against what is left. A session's requests may run at
// once, so what it notes is atomic.
type carrier struct {
	origin string
	token  string
	base   http.RoundTripper

	left                          atomic.Int64
	refused, redirected, exceeded atomic.Bool
}

// RoundTrip implements http.RoundTripper.
func (c *carrier) RoundTrip(req *http.Request) (*http.Response, error) {
	if origin(req.URL) != c.origin {
		c.redirected.Store(true)
		return nil, errOtherOrigin
	}
	if c.token != "" {
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	// MCP's authorization answers an invalid token 401 and one short
	// of a scope 403; signing in again answers both.
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.refused.Store(true)
	}
	resp.Body = &bounded{ReadCloser: resp.Body, carrier: c}
	return resp, nil
}

// redirect is the http.Client's CheckRedirect. RoundTrip refuses one
// to another origin; set, it also keeps the SDK's own policy, which an
// environment variable can loosen, from taking its place.
func redirect(_ *http.Request, via []*http.Request) error {
	if len(via) >= redirects {
		return errRedirects
	}
	return nil
}

// redact answers s with no trace of the token.
func (c *carrier) redact(s string) string {
	if c.token == "" {
		return s
	}
	return strings.ReplaceAll(s, c.token, "[token]")
}

// bounded is a response body that fails once the session has read
// more than it may.
type bounded struct {
	io.ReadCloser
	carrier *carrier
}

func (b *bounded) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if b.carrier.left.Add(-int64(n)) < 0 {
		b.carrier.exceeded.Store(true)
		return 0, errTooLarge
	}
	return n, err
}
