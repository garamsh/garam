package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/publicaddr"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// errRefused is a destination the workspace's rules do not allow.
var errRefused = errors.New("the workspace's egress rules do not allow it")

// egressRules is what a workspace may reach: its spec's rules, or with none, the public network
// where the place turned it on (NET-1). A Command's rules are host names instead.
type egressRules struct {
	rules  []v1alpha1.EgressRule
	public bool
	// any lets every destination through: developer mode's.
	any bool
	// hosts, where set, are the names a Command may reach, on port 443 at a public address alone.
	hosts []string
	// login are the engine's own sign-in and model hosts (Profile.Hosts): each is reached on port 443
	// at a public address that is not the host's own whatever else the rules say, and its stream is
	// tunnelled unopened (bot ADR 0099 decision 5).
	login []string
}

func newEgressRules(rules []v1alpha1.EgressRule, public bool) egressRules {
	return egressRules{rules: rules, public: public && len(rules) == 0}
}

// hostRules lets a Command reach port 443 of the names hosts allows, at a public address that is not
// the host's own: each is a name, or "*." and a domain, which allows the domain's subdomains alone.
func hostRules(hosts []string) egressRules {
	return egressRules{hosts: hosts, public: true}
}

// allowsHost reports whether a destination named host may be reached: with no host names, any may
// be, and the addresses decide.
func (r egressRules) allowsHost(host string) bool {
	if len(r.hosts) == 0 {
		return true
	}

	return hostIn(r.hosts, host)
}

// loginHost reports whether host is one of the engine's own sign-in and model hosts.
func (r egressRules) loginHost(host string) bool {
	return len(r.login) > 0 && hostIn(r.login, host)
}

// loginAllows reports whether a login host's address and port may be reached: port 443 of a public
// address that is not the host's own.
func loginAllows(addr netip.Addr, port uint16) bool {
	addr = addr.Unmap()

	return port == 443 && publicaddr.Is(addr) && !hostAddress(addr)
}

// hostIn reports whether host is one of names: each a name, or "*." and a domain, which takes the
// domain's subdomains alone.
func hostIn(names []string, host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, allowed := range names {
		if domain, ok := strings.CutPrefix(allowed, "*."); ok {
			if strings.HasSuffix(host, "."+domain) {
				return true
			}
		} else if host == allowed {
			return true
		}
	}

	return false
}

// allows reports whether the workspace may open a TCP connection to addr on port. A spec with
// rules is held to them; a rule-less one on the public network reaches a public address
// (publicaddr.Is) that is not the host's own (NET-1). UDP leaves no workspace, so a UDP rule allows
// nothing here.
func (r egressRules) allows(addr netip.Addr, port uint16) bool {
	addr = addr.Unmap()
	if r.any {
		return true
	}
	if len(r.hosts) > 0 && port != 443 {
		return false
	}
	if len(r.rules) > 0 {
		for _, rule := range r.rules {
			if rule.Protocol == v1alpha1.ProtocolTCP && rule.Prefix.Contains(addr) && portIn(rule.Ports, port) {
				return true
			}
		}
		return false
	}
	if !r.public || !publicaddr.Is(addr) {
		return false
	}

	return !hostAddress(addr)
}

func portIn(ranges []v1alpha1.PortRange, port uint16) bool {
	if len(ranges) == 0 {
		return true
	}
	for _, r := range ranges {
		if port >= r.First && port <= r.Last {
			return true
		}
	}

	return false
}

// hostAddress reports whether addr is one of the host's own: a workspace on the public network
// reaches none (NET-1). An address the host cannot list counts as its own.
func hostAddress(addr netip.Addr) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return true
	}
	for _, a := range addrs {
		if prefix, err := netip.ParsePrefix(a.String()); err == nil && prefix.Addr().Unmap() == addr {
			return true
		}
	}

	return false
}

// egressProxy is one workspace's HTTP proxy on the host: CONNECT for any TCP stream, and an
// absolute-form request for plain HTTP. It resolves each destination itself and connects only to an
// address the rules allow, so a name cannot lead a workspace anywhere its rules do not.
type egressProxy struct {
	rules     egressRules
	listener  net.Listener
	server    *http.Server
	forward   *httputil.ReverseProxy
	log       *slog.Logger
	tunnels   sync.WaitGroup
	closeOnce sync.Once
}

// startEgress serves the proxy on a Unix socket at path.
func startEgress(path string, rules egressRules, log *slog.Logger) (*egressProxy, error) {
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	e := &egressProxy{rules: rules, listener: listener, log: log}
	e.forward = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.Out.Host = r.In.Host },
		Transport: &http.Transport{
			DialContext:           e.dial,
			ResponseHeaderTimeout: 5 * time.Minute,
		},
		ErrorHandler: e.refuse,
	}
	e.server = &http.Server{Handler: e, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = e.server.Serve(listener) }()

	return e, nil
}

func (e *egressProxy) close() {
	e.closeOnce.Do(func() { _ = e.server.Close() })
}

func (e *egressProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodConnect:
		e.connect(w, r)
	case r.URL.IsAbs() && r.URL.Scheme == "http":
		e.forward.ServeHTTP(w, r)
	default:
		http.Error(w, "the egress proxy takes CONNECT or an absolute http URL", http.StatusBadRequest)
	}
}

// connect opens a tunnel to the request's host:port, when the rules allow it.
func (e *egressProxy) connect(w http.ResponseWriter, r *http.Request) {
	upstream, err := e.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		e.refuse(w, r, err)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		upstream.Close()
		http.Error(w, "the connection cannot be taken over", http.StatusInternalServerError)
		return
	}
	client, buffered, err := hijacker.Hijack()
	if err != nil {
		upstream.Close()
		return
	}
	if _, err := client.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n")); err != nil {
		client.Close()
		upstream.Close()
		return
	}
	e.tunnels.Add(1)
	go func() {
		defer e.tunnels.Done()
		defer client.Close()
		defer upstream.Close()
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(upstream, buffered)
			closeWrite(upstream)
			close(done)
		}()
		_, _ = io.Copy(client, upstream)
		closeWrite(client)
		<-done
	}()
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

// refuse answers a destination the rules do not allow with 403, and any other failure with 502.
func (e *egressProxy) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errRefused) {
		e.log.Info("egress refused", "destination", r.Host)
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	http.Error(w, err.Error(), http.StatusBadGateway)
}

// dial resolves address's host and connects to the first of its addresses the rules allow. Where
// the rules name hosts, a destination that is no name they allow is refused before it is resolved.
func (e *egressProxy) dial(ctx context.Context, _, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	login := e.rules.loginHost(host)
	if !login && !e.rules.allowsHost(host) {
		return nil, fmt.Errorf("%w: %s", errRefused, address)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return nil, fmt.Errorf("port %q", portText)
	}
	var addrs []netip.Addr
	if addr, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{addr}
	} else if addrs, err = net.DefaultResolver.LookupNetIP(ctx, "ip", host); err != nil {
		return nil, err
	}
	var d net.Dialer
	refused := true
	var last error
	for _, addr := range addrs {
		if !e.rules.allows(addr, uint16(port)) && (!login || !loginAllows(addr, uint16(port))) {
			continue
		}
		refused = false
		conn, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(addr.Unmap(), uint16(port)).String())
		if err == nil {
			return conn, nil
		}
		last = err
	}
	if refused {
		return nil, fmt.Errorf("%w: %s", errRefused, address)
	}

	return nil, last
}
