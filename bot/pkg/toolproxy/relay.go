package toolproxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	toolproxy "github.com/garamsh/garam/bot/api/tool-proxy/v1alpha1"
)

// Relay is the place's issuer, to whose controller-mode entries a Proxy relays calls (CTRL-4).
type Relay struct {
	// Entries are the names of the entries relayed. A call of any other is answered 404.
	Entries []string
	// URL is the issuer's https base URL, which ControllerPath and the entry's name are sent below.
	URL *url.URL
	// Roots answers the roots the issuer's certificate is verified against, asked for each connection,
	// so a root the issuer rotates to is taken.
	Roots func(ctx context.Context) (*x509.CertPool, error)
	// PerSource and AtOnce bound the calls relayed at once, of one address that sends them and of all.
	// Zero is 16 and 128. A call above either is answered 429, and no other call of the proxy counts.
	PerSource, AtOnce int
	// BodyTimeout bounds how long a relayed call's body may take to arrive. Zero is 30 seconds.
	BodyTimeout time.Duration
}

// The defaults of a Relay's bounds. A call's body passes through as it arrives, so what AtOnce calls
// hold is their buffers and not their bodies.
const (
	relayPerSource   = 16
	relayAtOnce      = 128
	relayBodyTimeout = 30 * time.Second
)

// relay sends the calls of the entries a Relay names to the place's issuer.
type relay struct {
	entries     []string
	proxy       *httputil.ReverseProxy
	slots       *slots
	bodyTimeout time.Duration
}

// slots counts the calls relayed at once, by the address that sends them.
type slots struct {
	mu                sync.Mutex
	perSource, atOnce int
	total             int
	bySource          map[string]int
}

// take holds a slot for source until the returned release, and answers false where none is free.
func (s *slots) take(source string) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= s.atOnce || s.bySource[source] >= s.perSource {
		return nil, false
	}
	s.total++
	s.bySource[source]++
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.total--
		if s.bySource[source]--; s.bySource[source] == 0 {
			delete(s.bySource, source)
		}
	}, true
}

// errNotSent is a relayed call that reached the issuer with none of its request.
var errNotSent = errors.New("none of the call was sent")

// sending marks the errors of the calls none of which was written to a connection. It traces the
// request it is handed, whose context upstream has already detached from the call's.
type sending struct{ base http.RoundTripper }

func (s sending) RoundTrip(r *http.Request) (*http.Response, error) {
	var sent atomic.Bool
	ctx := httptrace.WithClientTrace(r.Context(), &httptrace.ClientTrace{
		WroteHeaderField: func(string, []string) { sent.Store(true) },
	})
	response, err := s.base.RoundTrip(r.WithContext(ctx))
	if err != nil && !sent.Load() {
		return nil, fmt.Errorf("%w: %w", errNotSent, err)
	}
	return response, err
}

// arriving is a relayed call's body as it arrives, which keeps why it stopped short of its end.
type arriving struct {
	io.ReadCloser
	failed atomic.Pointer[error]
}

func (a *arriving) Read(p []byte) (int, error) {
	n, err := a.ReadCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		a.failed.Store(&err)
	}
	return n, err
}

// newRelay returns the relay of cfg. The issuer is at an address the place gave, so it is dialed
// without the check the tools' servers are (SEC-4), and over a transport of its own.
func newRelay(cfg Relay, timeout time.Duration, log *slog.Logger) (*relay, error) {
	switch {
	case cfg.URL == nil || cfg.URL.Scheme != "https" || cfg.URL.Host == "":
		return nil, errors.New("a relay is given the https URL of the place's issuer")
	case cfg.Roots == nil || len(cfg.Entries) == 0:
		return nil, errors.New("a relay is given the issuer's roots and the entries it relays")
	}
	for _, entry := range cfg.Entries {
		if !toolproxy.IsToolName(entry) {
			return nil, errors.New("a relayed entry's name is no tool name")
		}
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport := upstream{base: sending{base: &http.Transport{
		Proxy: nil,
		DialTLSContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			roots, err := cfg.Roots(ctx)
			if err != nil {
				return nil, err
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			verified := &tls.Dialer{NetDialer: dialer, Config: &tls.Config{
				RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12,
			}}
			return verified.DialContext(ctx, network, address)
		},
		IdleConnTimeout: 90 * time.Second, DisableCompression: true,
	}}, timeout: timeout}
	base := *cfg.URL
	if cfg.PerSource <= 0 {
		cfg.PerSource = relayPerSource
	}
	if cfg.AtOnce <= 0 {
		cfg.AtOnce = relayAtOnce
	}
	if cfg.BodyTimeout <= 0 {
		cfg.BodyTimeout = relayBodyTimeout
	}
	held := &slots{perSource: cfg.PerSource, atOnce: cfg.AtOnce, bySource: map[string]int{}}
	return &relay{entries: slices.Clone(cfg.Entries), slots: held, bodyTimeout: cfg.BodyTimeout, proxy: &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			to := base
			to.Path = strings.TrimRight(base.Path, "/") + pr.In.URL.Path
			to.RawPath, to.RawQuery = "", ""
			pr.Out.URL, pr.Out.Host, pr.Out.Trailer = &to, to.Host, nil
			header := http.Header{}
			for _, name := range append([]string{toolproxy.HeaderAuthorization}, toolproxy.ForwardedHeaders...) {
				if values := pr.In.Header.Values(name); len(values) > 0 {
					header[http.CanonicalHeaderKey(name)] = slices.Clone(values)
				}
			}
			pr.Out.Header = header
		},
		Transport:      transport,
		FlushInterval:  -1,
		ModifyResponse: answered,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if body, ok := r.Context().Value(arrivingKey{}).(*arriving); ok {
				if failed := body.failed.Load(); failed != nil {
					refuseBody(w, *failed)
					return
				}
			}
			log.Warn("the place's issuer did not answer a relayed call", "error", err)
			why := "the tool's server answered a redirect or could not be reached"
			// A POST that reached the issuer in part may have been done, and is not to be made again.
			if r.Method == http.MethodPost && !errors.Is(err, errNotSent) {
				why = relayUnknown
			}
			writeError(w, http.StatusBadGateway, toolproxy.CodeBadGateway, why)
		},
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}}, nil
}

// relayUnknown answers a relayed call that may have been done. The bot's model reads it.
const relayUnknown = "it is not known whether the call was done: do not make it again, " +
	"first list what is there and see whether it was done"

// arrivingKey is the context key of a relayed call's body.
type arrivingKey struct{}

// refuseBody answers a relayed call whose body stopped short, which the issuer never had whole: 413
// above MaxRequestBody (CALL-5), and otherwise by ending the connection (CALL-6).
func refuseBody(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, toolproxy.CodeTooLarge, "the body is above 4 MiB")
		return
	}
	panic(http.ErrAbortHandler)
}

// relayed answers a call below ControllerPath (CTRL-4). Only an entry the place named is sent on, with
// the call's own token, which the issuer verifies, and no credential of any tool. A call with no token
// of a tool token's form is refused before its body is read.
func (p *Proxy) relayed(w http.ResponseWriter, r *http.Request, entry string) {
	if p.relay != nil && r.ContentLength != 0 {
		// The server's own reading of the body, after a refusal too, ends at this time. A call with no
		// body is left alone: the server already reads its connection, and would cancel the call.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(p.relay.bodyTimeout))
	}
	if p.relay == nil || !slices.Contains(p.relay.entries, entry) {
		writeError(w, http.StatusNotFound, toolproxy.CodeNotFound, "the tool surface serves no such call")
		return
	}
	if !slices.Contains(toolproxy.CallMethods, r.Method) {
		writeError(w, http.StatusMethodNotAllowed, toolproxy.CodeInvalid, "POST, GET and DELETE alone")
		return
	}
	bearer := toolproxy.BearerToken(r.Header.Get(toolproxy.HeaderAuthorization))
	// A token of this proxy's own is another tool's, and is not handed on.
	if _, _, _, err := p.tokens.verify(bearer, p.cfg.Now()); err == nil {
		writeError(w, http.StatusForbidden, toolproxy.CodeForbidden, "the token is for another tool")
		return
	}
	if !formedAsToolToken(bearer) {
		w.Header().Set(toolproxy.HeaderAuthenticate, `Bearer error="invalid_token"`)
		writeError(w, http.StatusUnauthorized, toolproxy.CodeInvalidToken, "the tool token is missing, invalid or expired")
		return
	}
	source, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		source = r.RemoteAddr
	}
	release, ok := p.relay.slots.take(source)
	if !ok {
		w.Header().Set(toolproxy.HeaderRetryAfter, "1")
		writeError(w, http.StatusTooManyRequests, toolproxy.CodeTemporarilyUnavailable, "too many calls are relayed at once: try again shortly")
		return
	}
	defer release()
	if r.ContentLength > toolproxy.MaxRequestBody {
		writeError(w, http.StatusRequestEntityTooLarge, toolproxy.CodeTooLarge, "the body is above 4 MiB")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), p.cfg.HeaderTimeout)
	defer cancel()
	if r.ContentLength != 0 {
		body := &arriving{ReadCloser: http.MaxBytesReader(w, r.Body, toolproxy.MaxRequestBody)}
		ctx = context.WithValue(ctx, arrivingKey{}, body)
		r.Body = body
	}
	p.relay.proxy.ServeHTTP(w, r.WithContext(ctx))
}
