// Package harnessproxy is the loopback proxy an adapter of the agent interface, v1alpha1
// (api/agent/v1alpha1), points its harness at for the egress gateway's LLM listener and each tool
// server: the proxy reads the key or token file for each request it forwards, as MODEL-1 and TOOL-1
// ask, where a harness reads a credential once or on a timer.
package harnessproxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

// Proxy is a loopback-only reverse proxy of one upstream. It exists because a harness reads a
// credential once, or on a timer, and the interface asks for the key or token file at each request
// (MODEL-1, TOOL-1): the harness is pointed at the proxy, which reads the file for every request
// it forwards and sets the Authorization header itself.
//
// It forwards to the one upstream it was made for and to nothing else (T-1): a request that names
// another target is refused before anything is read or sent, and a redirect of the upstream is
// handed back to the harness, never followed.
//
// It answers only a request whose path begins with the word it was made with, which URL holds: a
// workspace with no sandbox of its own has the PC's loopback, which every account of the PC reaches
// (garam ADR-0451 decision 10).
type Proxy struct {
	upstream *url.URL
	// word is the first element of every path it answers, a secret of this proxy's alone.
	word      string
	tokenFile string
	// trustFile, where set, holds the roots the upstream's certificate is verified against, alone,
	// read for each request (TOOL-2). Empty, the system's roots verify it.
	trustFile string
	// exact makes every request go to the upstream URL itself, as an MCP server is one URL. Else
	// the request's path is appended to the upstream's, as the egress gateway's listener's base URL is.
	exact bool
	// proxied sends through the proxy the environment names, as the
	// workspace has no other way out.
	proxied bool
	// socket, where set, is the Unix socket the upstream is served at, its endpoint at its root, which
	// every request is sent to whatever the upstream URL's host names (TOOL-3); carrier reaches it.
	socket  string
	carrier http.RoundTripper
	log     *slog.Logger

	listener net.Listener
	server   *http.Server

	// trusted is the trust file's content the transport trusting it was made for.
	mu       sync.Mutex
	trusted  []byte
	verifier *http.Transport
}

// socketUpstream is the upstream URL of a server at a socket: the socket's root, of no host the
// network reaches, as a request to it is sent to the socket alone.
const socketUpstream = "http://localhost/"

// Start listens on a port the kernel picks, on 127.0.0.1 only, and serves until close. An upstream
// of plain http at egresssocket.LLMHost, the PC's egress gateway's LLM listener, is reached through
// the proxy the environment names, which sends it to the Bot's LLM socket (bot ADR 0096): that name
// resolves nowhere else. Every other upstream is reached directly.
func Start(upstream, tokenFile, trustFile string, exact bool, log *slog.Logger) (*Proxy, error) {
	p := &Proxy{tokenFile: tokenFile, trustFile: trustFile, exact: exact, log: log}
	if u, err := url.Parse(upstream); err == nil && u.Scheme == "http" && strings.EqualFold(u.Host, egresssocket.LLMHost) {
		carrier := transport.Clone()
		carrier.Proxy = http.ProxyFromEnvironment
		p.carrier = carrier
	}
	return listenProxy(p, upstream)
}

// StartCloud is a proxy of a cloud's own model API at upstream, which
// the workspace reaches through the proxy its environment names. The
// egress gateway behind that proxy opens the connection to put the key
// in, so its certificate is verified against the roots the workspace's
// tools trust.
func StartCloud(upstream, tokenFile string, log *slog.Logger) (*Proxy, error) {
	return listenProxy(&Proxy{tokenFile: tokenFile, trustFile: os.Getenv("SSL_CERT_FILE"), proxied: true, log: log}, upstream)
}

// StartSocket is a proxy of the MCP server at the Unix socket path, its endpoint the socket's
// root (TOOL-3). It reaches that socket alone, and verifies nothing, since a socket is no network. A request
// waits for a server that is away for a moment (holder).
func StartSocket(path, tokenFile string, log *slog.Logger) (*Proxy, error) {
	return listenProxy(&Proxy{tokenFile: tokenFile, exact: true, socket: path, carrier: newHolder(path, tokenFile, log), log: log}, socketUpstream)
}

func listenProxy(p *Proxy, upstream string) (*Proxy, error) {
	u, err := url.Parse(upstream)
	if err != nil {
		return nil, fmt.Errorf("upstream: %w", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	p.upstream, p.listener, p.word = u, l, rand.Text()
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.server.Serve(l) }()

	return p, nil
}

// errToolRefused is a tool's server that answered 401.
var errToolRefused = errors.New("the tool's server refused the token")

// URL is where the harness reaches the proxy. It holds the proxy's word, so it is logged nowhere.
func (p *Proxy) URL() string { return "http://" + p.listener.Addr().String() + "/" + p.word }

// BeginRun tells the proxies that a run begins, and answers what tells them it has ended, which is called
// once the harness's run returns: a request that waits for a tool's server waits no longer than its run.
func BeginRun(proxies map[string]*Proxy) (end func()) {
	var ends []context.CancelFunc
	for _, p := range proxies {
		if h, ok := p.carrier.(*holder); ok {
			ends = append(ends, h.begin())
		}
	}

	return func() {
		for _, end := range ends {
			end()
		}
	}
}

// Close stops the proxy.
func (p *Proxy) Close() { _ = p.server.Close() }

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !p.unworded(r.URL) {
		http.Error(w, "this proxy answers only its own URL", http.StatusForbidden)
		return
	}
	if reason := p.refusal(r); reason != "" {
		http.Error(w, reason, http.StatusForbidden)
		return
	}
	token, err := os.ReadFile(p.tokenFile)
	token = bytes.TrimSpace(token)
	if err != nil || len(token) == 0 {
		// Neither the path's content nor the error's text is sent on: the file's name is the
		// session's own, and the harness needs only to know that no token was there.
		p.log.Warn("the token file cannot be read", "upstream", p.upstream.Host)
		http.Error(w, "no token to forward", http.StatusBadGateway)
		return
	}
	carrier, err := p.transport()
	if err != nil {
		p.log.Warn("the trust file cannot be read, or holds no certificate", "upstream", p.upstream.Host)
		http.Error(w, "no trust to verify the upstream with", http.StatusBadGateway)
		return
	}
	// What the harness sent as its credential, whatever it is, is replaced.
	r.Header.Del("Authorization")
	r.Header.Del("X-Api-Key")
	r.Header.Set("Authorization", "Bearer "+string(token))
	(&httputil.ReverseProxy{
		Rewrite: func(out *httputil.ProxyRequest) {
			out.SetURL(p.upstream)
			if p.exact {
				out.Out.URL.Path, out.Out.URL.RawPath = p.upstream.Path, p.upstream.RawPath
			}
		},
		Transport:     carrier,
		FlushInterval: -1,
		ModifyResponse: func(resp *http.Response) error {
			// An MCP client that reads a 401 starts a sign-in of its own, and Claude Code writes the server
			// into its login file (bot ADR 0109). A model's 401 is the engine's to read.
			if p.exact && resp.StatusCode == http.StatusUnauthorized {
				return errToolRefused
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if errors.Is(err, errToolRefused) {
				p.log.Warn("a tool's server refused the token", "upstream", p.upstream.Host)
				http.Error(w, "the tool's server refused its token", http.StatusBadGateway)
				return
			}
			// The error names the upstream's address and nothing of the request.
			p.log.Warn("the upstream did not answer", "upstream", p.upstream.Host, "error", err)
			http.Error(w, "the upstream did not answer", http.StatusBadGateway)
		},
	}).ServeHTTP(w, r)
}

// unworded takes the proxy's word off the front of u's path, and reports whether it was there.
func (p *Proxy) unworded(u *url.URL) bool {
	word, rest, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
	if subtle.ConstantTimeCompare([]byte(word), []byte(p.word)) != 1 {
		return false
	}
	u.Path = "/" + rest
	// An escaped form that still begins with the word as it is written keeps its escapes; any other is
	// written again from the path.
	raw, worded := strings.CutPrefix(u.RawPath, "/"+p.word)
	if !worded {
		raw = ""
	}
	u.RawPath = raw

	return true
}

// refusal says why r is not a request for the upstream, "" when it is. Go's server takes the Host
// of a request in absolute form from its URI, and the target of a CONNECT is its path-less
// authority, so a request that names a target of its own (a proxy request) fails one of the first
// two checks. A Host that is not the proxy's own is also what a rebinding attempt sends, and a
// path that is not clean could climb out of the upstream's path.
func (p *Proxy) refusal(r *http.Request) string {
	switch {
	case r.Host != p.listener.Addr().String():
		return "this proxy answers only the address it listens on"
	case !clean(r.URL.Path):
		return "the path is not clean"
	case p.exact && r.URL.Path != "/":
		return "this proxy serves one URL"
	}

	return ""
}

// clean reports whether p has no empty, "." or ".." element, a trailing slash aside.
func clean(p string) bool {
	c := path.Clean(p)

	return p != "" && (p == c || p == c+"/")
}

// transport answers the transport a request is sent with: one that trusts the trust file's roots
// alone, as the file holds them now, where the proxy has one, and transport otherwise (TOOL-2). A
// file that changed gets a new one, and the one before it closes its idle connections.
func (p *Proxy) transport() (http.RoundTripper, error) {
	if p.carrier != nil {
		return p.carrier, nil
	}
	if p.trustFile == "" {
		if p.proxied {
			return outward, nil
		}
		return transport, nil
	}
	read, err := os.ReadFile(p.trustFile)
	if err != nil {
		return nil, errors.New("the trust file cannot be read")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.verifier != nil && bytes.Equal(read, p.trusted) {
		return p.verifier, nil
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(read) {
		return nil, errors.New("the trust file holds no certificate")
	}
	if p.verifier != nil {
		p.verifier.CloseIdleConnections()
	}
	verifier := transport.Clone()
	if p.proxied {
		verifier.Proxy = http.ProxyFromEnvironment
	}
	verifier.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	p.trusted, p.verifier = read, verifier
	return verifier, nil
}

// transport sends to the upstream directly: the environment's HTTP_PROXY is not read, and a
// redirect is never followed, as ReverseProxy does not follow one.
var transport = &http.Transport{
	Proxy:                 nil,
	DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 10 * time.Minute,
	IdleConnTimeout:       time.Minute,
	ForceAttemptHTTP2:     false,
}

// outward is transport through the proxy the environment names.
var outward = func() *http.Transport {
	t := transport.Clone()
	t.Proxy = http.ProxyFromEnvironment

	return t
}()

// proxyNames are the variables that name the proxy a workspace sends out through, which the host
// sandbox sets, since its network has nothing but loopback and its proxy (ADR 0220).
var proxyNames = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy"}

// trustNames are the variables that name the file of roots a workspace's tools trust, which the
// host sandbox sets where the workspace reaches the PC's egress gateway, whose CA is among them.
var trustNames = []string{"SSL_CERT_FILE", "REQUESTS_CA_BUNDLE", "CURL_CA_BUNDLE", "GIT_SSL_CAINFO", "NODE_EXTRA_CA_CERTS"}

// proxyAsksVariable is the place's, which spells it for itself: set, the proxy variables carry a word
// made for this run, which the proxy asks every program for.
const proxyAsksVariable = "GARAM_BOT_PROXY_ASKS"

// ProxyAsks reports whether the proxy of this run asks for the word in the proxy variables.
func ProxyAsks() bool { return os.Getenv(proxyAsksVariable) != "" }

// Redact is text with the word of this run's proxy starred out, as it is and as the header carries it, so
// that what a program printed of its proxy's address is not passed on with it. The stars are as many as
// what they cover.
func Redact(text string) string {
	if !ProxyAsks() {
		return text
	}
	for _, name := range proxyNames {
		u, err := url.Parse(os.Getenv(name))
		if err != nil || u.User == nil {
			continue
		}
		word, _ := u.User.Password()
		if word == "" {
			continue
		}
		for _, secret := range []string{word, base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + word))} {
			text = strings.ReplaceAll(text, secret, strings.Repeat("*", len(secret)))
		}
	}

	return text
}

// EgressEnv is the adapter's proxy variables and the variables that name the roots its tools trust,
// to pass on to its harness so it and the tools it runs reach what the workspace may reach. A proxy
// address that carries a user's name or password is not passed on, since nothing that is a
// credential reaches the harness from the adapter's own environment (MODEL-1), except where it is the
// run's own word to its proxy (ProxyAsks), which opens that proxy and nothing else.
func EgressEnv() []string {
	var env []string
	for _, name := range proxyNames {
		value := os.Getenv(name)
		if value == "" {
			continue
		}
		if u, err := url.Parse(value); err == nil && u.User != nil && !ProxyAsks() {
			continue
		}
		env = append(env, name+"="+value)
	}
	for _, name := range trustNames {
		if value := os.Getenv(name); value != "" {
			env = append(env, name+"="+value)
		}
	}

	return env
}
