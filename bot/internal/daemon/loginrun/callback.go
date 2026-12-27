package loginrun

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sync/atomic"
	"time"
)

// Codex's browser sign-in (bot ADR 0139) listens on its sandbox's loopback and names the one address
// its provider sends the person's browser back to.
const (
	codexCallbackPort = 1455
	codexCallbackHost = "127.0.0.1:1455"
	codexCallbackPath = "/auth/callback"
	codexRedirect     = "http://" + codexCallbackHost + codexCallbackPath
)

// callbackClosing bounds how long an answer still being written may hold the close of the way back.
const callbackClosing = 5 * time.Second

// callback is the way back of one browser sign-in: it listens on this PC's loopback while the sign-in
// runs, and hands the engine in its sandbox the one call its provider sends the browser with. That
// call's query holds the sign-in's code, so nothing of a request is logged.
type callback struct {
	server   *http.Server
	listener net.Listener
	dial     atomic.Pointer[func(context.Context) (net.Conn, error)]
}

// listenCallback opens the way back at address, which is on the loopback.
func listenCallback(address string) (*callback, error) {
	if at, err := netip.ParseAddrPort(address); err != nil || !at.Addr().IsLoopback() {
		return nil, fmt.Errorf("%q is no loopback address", address)
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, err
	}
	c := &callback{listener: listener}
	c.server = &http.Server{
		Handler:           c,
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	c.server.SetKeepAlivesEnabled(false)
	go func() { _ = c.server.Serve(listener) }()

	return c, nil
}

// reach is how the engine's own listener is dialled.
func (c *callback) reach(dial func(context.Context) (net.Conn, error)) { c.dial.Store(&dial) }

// close ends the listening, once what is being answered has been.
func (c *callback) close() {
	// The port is free once this returns, also where the server has not begun to serve.
	_ = c.listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), callbackClosing)
	defer cancel()
	if c.server.Shutdown(ctx) != nil {
		_ = c.server.Close()
	}
}

// ServeHTTP hands the engine the provider's return and answers its result page. The engine checks the
// state of the sign-in. It redirects to that page with tokens in the address, so the redirect is
// followed here and never handed to the browser.
func (c *callback) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != http.MethodGet || r.Host != codexCallbackHost || r.URL.Path != codexCallbackPath {
		http.NotFound(w, r)
		return
	}
	dial := c.dial.Load()
	if dial == nil {
		http.Error(w, "The sign-in is not ready.", http.StatusServiceUnavailable)
		return
	}
	engine := &http.Transport{
		DisableKeepAlives: true,
		DialContext:       func(ctx context.Context, _, _ string) (net.Conn, error) { return (*dial)(ctx) },
	}
	ask := func(path, query string) (*http.Response, error) {
		address := url.URL{Scheme: "http", Host: codexCallbackHost, Path: path, RawQuery: query}
		asked, err := http.NewRequestWithContext(r.Context(), http.MethodGet, address.String(), nil)
		if err != nil {
			return nil, err
		}

		return engine.RoundTrip(asked)
	}
	answered, err := ask(codexCallbackPath, r.URL.RawQuery)
	if err != nil {
		http.Error(w, "The sign-in did not answer.", http.StatusBadGateway)
		return
	}
	if answered.StatusCode >= 300 && answered.StatusCode < 400 {
		_ = answered.Body.Close()
		to, err := url.Parse(answered.Header.Get("Location"))
		if err != nil || to.Scheme != "http" || to.Path != "/success" ||
			to.Host != codexCallbackHost && to.Host != "localhost:1455" {
			// The engine took the sign-in and sends the browser to a page elsewhere.
			_, _ = io.WriteString(w, "Return to Garam.")
			return
		}
		if answered, err = ask(to.Path, to.RawQuery); err != nil {
			http.Error(w, "The sign-in did not answer.", http.StatusBadGateway)
			return
		}
	}
	defer answered.Body.Close()
	if kind := answered.Header.Get("Content-Type"); kind != "" {
		w.Header().Set("Content-Type", kind)
	}
	w.WriteHeader(answered.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(answered.Body, maxAnswer))
}
