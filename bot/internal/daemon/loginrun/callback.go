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
	"sync"
	"sync/atomic"
	"time"
)

// Codex's browser sign-in (bot ADR 0139) listens on its sandbox's loopback and names the one address
// its provider sends the person's browser back to.
const (
	codexCallbackPort = 1455
	// codexPageHost is where Codex's sign-in page is.
	codexPageHost     = "auth.openai.com"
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
	// owner is the uid of the user who started the sign-in, the one whose calls are taken, and table
	// where a caller's uid is read.
	owner int
	table string

	mu sync.Mutex
	// unanswered are the connections no call is being answered on, closed with the listening.
	unanswered map[net.Conn]struct{}
	closed     bool
}

// connKey is the context key a request's connection is kept under.
type connKey struct{}

// listenCallback opens the way back at address, which is on the loopback, to the calls of uid owner.
func listenCallback(address string, owner int) (*callback, error) {
	if at, err := netip.ParseAddrPort(address); err != nil || !at.Addr().IsLoopback() {
		return nil, fmt.Errorf("%q is no loopback address", address)
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, err
	}
	c := &callback{listener: listener, owner: owner, table: socketTable, unanswered: map[net.Conn]struct{}{}}
	c.server = &http.Server{
		Handler:           c,
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
		ConnState:         c.track,
		ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
			return context.WithValue(ctx, connKey{}, conn)
		},
	}
	c.server.SetKeepAlivesEnabled(false)
	go func() { _ = c.server.Serve(listener) }()

	return c, nil
}

// reach is how the engine's own listener is dialled.
func (c *callback) reach(dial func(context.Context) (net.Conn, error)) { c.dial.Store(&dial) }

// track keeps the connections no call is being answered on.
func (c *callback) track(conn net.Conn, state http.ConnState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch state {
	case http.StateNew:
		if c.closed {
			_ = conn.Close()
			return
		}
		c.unanswered[conn] = struct{}{}
	case http.StateClosed, http.StateHijacked:
		delete(c.unanswered, conn)
	}
}

// answering takes the request's connection out of those the end of the listening closes.
func (c *callback) answering(r *http.Request) {
	conn, ok := r.Context().Value(connKey{}).(net.Conn)
	if !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.unanswered, conn)
}

// fromOwner says that the request's caller is the user who started the sign-in. One whose uid cannot be
// read is not.
func (c *callback) fromOwner(r *http.Request) bool {
	here, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	if !ok {
		return false
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	uid, err := socketUID(c.table, here.AddrPort(), peer)

	return err == nil && uid == c.owner
}

// close ends the listening, once what is being answered has been.
func (c *callback) close() {
	// The port is free once this returns, also where the server has not begun to serve.
	_ = c.listener.Close()
	c.mu.Lock()
	c.closed = true
	for conn := range c.unanswered {
		_ = conn.Close()
	}
	c.mu.Unlock()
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
	if !c.fromOwner(r) {
		http.Error(w, "This sign-in takes no call from here.", http.StatusForbidden)
		return
	}
	c.answering(r)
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
