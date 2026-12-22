package toolproxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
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
}

// relay sends the calls of the entries a Relay names to the place's issuer.
type relay struct {
	entries []string
	proxy   *httputil.ReverseProxy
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
	transport := upstream{base: &http.Transport{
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
	}, timeout: timeout}
	base := *cfg.URL
	return &relay{entries: slices.Clone(cfg.Entries), proxy: &httputil.ReverseProxy{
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
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log.Warn("the place's issuer did not answer a relayed call", "error", err)
			writeError(w, http.StatusBadGateway, toolproxy.CodeBadGateway, "the tool's server answered a redirect or could not be reached")
		},
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}}, nil
}

// relayed answers a call below ControllerPath (CTRL-4). Only an entry the place named is sent on, with
// the call's own token, which the issuer verifies, and no credential of any tool.
func (p *Proxy) relayed(w http.ResponseWriter, r *http.Request, entry string) {
	if p.relay == nil || !slices.Contains(p.relay.entries, entry) {
		writeError(w, http.StatusNotFound, toolproxy.CodeNotFound, "the tool surface serves no such call")
		return
	}
	if !slices.Contains(toolproxy.CallMethods, r.Method) {
		writeError(w, http.StatusMethodNotAllowed, toolproxy.CodeInvalid, "POST, GET and DELETE alone")
		return
	}
	// A token of this proxy's own is another tool's, and is not handed on.
	if _, _, err := p.tokens.verify(toolproxy.BearerToken(r.Header.Get(toolproxy.HeaderAuthorization)), p.cfg.Now()); err == nil {
		writeError(w, http.StatusForbidden, toolproxy.CodeForbidden, "the token is for another tool")
		return
	}
	if !holdBody(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), p.cfg.HeaderTimeout)
	defer cancel()
	p.relay.proxy.ServeHTTP(w, r.WithContext(ctx))
}
