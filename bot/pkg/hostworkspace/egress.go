package hostworkspace

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/api/publicaddr"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/hostnet"
	"github.com/garamsh/garam/bot/internal/loginrenewal"
	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// errRefused is a destination the workspace's rules do not allow.
var errRefused = errors.New("the workspace's egress rules do not allow it")

// egressRules is what a workspace may reach: its spec's rules, or with none, the public network
// where the place turned it on (NET-1).
type egressRules struct {
	rules  []v1alpha1.EgressRule
	public bool
	// any lets every destination through: that of a run with no sandbox.
	any bool
	// login are the engine's own sign-in and model hosts (Profile.Hosts): each is reached on port 443
	// at a public address outside the PC's networks whatever else the rules say, and its stream is
	// tunnelled unopened (bot ADR 0099 decision 5).
	login []string
	// renewing is told of each connection to the one of login where the engine renews its login.
	renewing renewing
	// gateway, where set, is the Bot's way through the PC's egress gateway: a destination it serves
	// for the Bot goes through the Bot's proxy socket rather than straight out.
	gateway *gatewayRoute
	// names, where set, is all the rules there are: the browser's. Only a host of the list is
	// reached, on port 80 or 443, at a public address outside the PC's networks, so a name that
	// resolves to a loopback, private, link-local or node address is refused as an address is.
	names []string
	// pcTold is set where whoever made the rules follows the addresses of a PC around this Linux, which the
	// proxy then does too: with none told in its own environment, it reaches nothing.
	pcTold bool
	// turns, where set, is the Bot's turn folder (TurnDir): a connection to GitHub is recorded against its
	// turn, and refused where the turn is kept from GitHub.
	turns string
	// browser is set for the proxy of a Bot's browser, which a person may hold (HoldForPerson) and may use
	// between tasks.
	browser bool
}

// newBrowserRules are the rules of a browser sandbox, which reaches the names alone.
func newBrowserRules(names []string) egressRules {
	return egressRules{names: append([]string{}, names...)}
}

// browserPort reports whether port is one a browser sandbox reaches, those its target's http and https pages use.
func browserPort(port uint16) bool { return port == 80 || port == 443 }

func newEgressRules(rules []v1alpha1.EgressRule, public bool) egressRules {
	return egressRules{rules: rules, public: public && len(rules) == 0}
}

// loginHost reports whether host is one of the engine's own sign-in and model hosts.
func (r egressRules) loginHost(host string) bool {
	return len(r.login) > 0 && hostIn(r.login, host)
}

// loginAllows reports whether a login host's address and port may be reached: port 443 of a public
// address.
func loginAllows(addr netip.Addr, port uint16) bool {
	addr = addr.Unmap()

	return port == 443 && publicaddr.Is(addr)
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
// (publicaddr.Is). UDP leaves no workspace, so a UDP rule allows nothing here. What of it is the host's own
// or its networks' the proxy refuses (egressProxy.refusesPC).
func (r egressRules) allows(addr netip.Addr, port uint16) bool {
	addr = addr.Unmap()
	if r.any {
		return true
	}
	if r.names != nil {
		return browserPort(port) && publicaddr.Is(addr)
	}
	if len(r.rules) > 0 {
		for _, rule := range r.rules {
			if rule.Protocol == v1alpha1.ProtocolTCP && rule.Prefix.Contains(addr) && portIn(rule.Ports, port) {
				return true
			}
		}
		return false
	}

	return r.public && publicaddr.Is(addr)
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

// egressProxy is one workspace's HTTP proxy on the host: CONNECT for any TCP stream, and an
// absolute-form request for plain HTTP. It resolves each destination itself and connects only to an
// address the rules allow, so a name cannot lead a workspace anywhere its rules do not.
type egressProxy struct {
	rules    egressRules
	listener net.Listener
	server   *http.Server
	forward  *httputil.ReverseProxy
	// llm forwards an absolute http URL of egresssocket.LLMHost to the Bot's LLM socket, where the
	// rules have a gateway.
	llm       *httputil.ReverseProxy
	log       *slog.Logger
	net       hostnet.Net
	tunnels   sync.WaitGroup
	closeOnce sync.Once
	// closed ends with close what keeps the workspace's trusted roots in step.
	closed chan struct{}

	mu sync.Mutex
	// narrowed are rules a destination is held to beside rules, each of them (narrow).
	narrowed []egressRules
	// open are the connections to an address that the proxy let through.
	open map[*ruledConn]struct{}
	// pc is where the addresses of the PC around this Linux are told.
	pc pcaddress.Told
}

// ruledConn is an open connection to an address that the proxy let through.
type ruledConn struct {
	net.Conn
	proxy *egressProxy
	to    netip.AddrPort
	// login is set for one to an engine's login host, which the rules over addresses do not hold.
	login bool
}

// Close closes the connection, which narrower rules then close no more.
func (c *ruledConn) Close() error {
	c.proxy.mu.Lock()
	delete(c.proxy.open, c)
	c.proxy.mu.Unlock()

	return c.Conn.Close()
}

// CloseWrite ends the connection's write side.
func (c *ruledConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}

	return errors.ErrUnsupported
}

// narrow holds every destination to rules too, and closes each open connection to one they do not allow. The
// proxy's own rules and those of earlier calls stay, so none that was refused is let through. The engine's
// login hosts and what the PC's egress gateway serves are held to none of them.
func (e *egressProxy) narrow(rules egressRules) {
	e.mu.Lock()
	if !slices.ContainsFunc(e.narrowed, func(held egressRules) bool { return digest(held.told()) == digest(rules.told()) }) {
		e.narrowed = append(e.narrowed, rules)
	}
	var closed []*ruledConn
	for conn := range e.open {
		if !conn.login && !rules.allows(conn.to.Addr(), conn.to.Port()) {
			closed = append(closed, conn)
		}
	}
	e.mu.Unlock()
	e.closeAll(closed, errRefused.Error())
}

// closeAll closes conns and logs why.
func (e *egressProxy) closeAll(conns []*ruledConn, why string) {
	for _, conn := range conns {
		e.log.Info("egress closed", "destination", conn.to, "reason", why)
		_ = conn.Close()
	}
}

// refusesPC is why addr, which the rules let through, is not reached as the PC's: it is one of its addresses or
// in one of their networks, as they are now, or that cannot be told.
func (e *egressProxy) refusesPC(addr netip.Addr) error {
	if err := e.pc.Refuses(addr); err != nil {
		return err
	}
	if !e.heldToHere(addr) {
		return nil
	}
	here, err := e.net.Addresses()
	if err != nil {
		return err
	}
	if pcaddress.LeadsInto(here, addr) {
		return pcaddress.Refusal(addr)
	}

	return nil
}

// heldToHere reports whether addr is refused where it is this machine's own or in a network of it. Developer
// mode reaches everything, and an address that is not public is reached only by a rule that names it.
func (e *egressProxy) heldToHere(addr netip.Addr) bool { return !e.rules.any && publicaddr.Is(addr) }

// followPC closes every open connection to an address that became the PC's or one of its networks', until the
// proxy closes. While the addresses cannot be read, the open connections stay and dial opens none.
func (e *egressProxy) followPC(every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	told := pcNetworks{of: "the PC", read: e.pc.Networks}
	here := pcNetworks{of: "this machine", read: e.net.Addresses}
	if e.rules.any {
		here.read = func() ([]netip.Prefix, error) { return nil, nil }
	}
	for {
		select {
		case <-e.closed:
			return
		case <-ticker.C:
		}
		toldNow, hereNow := told.look(e.log), here.look(e.log)
		e.mu.Lock()
		var closed []*ruledConn
		for conn := range e.open {
			if to := conn.to.Addr(); pcaddress.LeadsInto(toldNow, to) || e.heldToHere(to) && pcaddress.LeadsInto(hereNow, to) {
				closed = append(closed, conn)
			}
		}
		e.mu.Unlock()
		e.closeAll(closed, "it became an address of this PC or of a network it is on")
	}
}

// pcNetworks are the networks of a PC as followPC reads them from one source, and what it logged of them.
type pcNetworks struct {
	of      string
	read    func() ([]netip.Prefix, error)
	unknown bool
	wide    map[netip.Prefix]bool
}

// look gives the networks as they are now, none where they cannot be read. It logs once when they become unknown
// or known, and once each network that is too wide to be one.
func (n *pcNetworks) look(log *slog.Logger) []netip.Prefix {
	networks, err := n.read()
	switch {
	case err != nil && !n.unknown:
		log.Warn("the addresses of "+n.of+" are not known, so new connections are refused", "error", err)
	case err == nil && n.unknown:
		log.Info("the addresses of " + n.of + " are known")
	}
	n.unknown = err != nil
	for _, p := range networks {
		if pcaddress.TooWide(p) && !n.wide[p] {
			if n.wide == nil {
				n.wide = map[netip.Prefix]bool{}
			}
			n.wide[p] = true
			log.Warn("a network of "+n.of+" is ignored: none is this wide", "network", p)
		}
	}

	return networks
}

// allows reports whether the rules over addresses, narrowed or not, let a connection to addr on port through.
func (e *egressProxy) allows(addr netip.Addr, port uint16) bool {
	e.mu.Lock()
	narrowed := e.narrowed
	e.mu.Unlock()

	return e.rules.allows(addr, port) && !slices.ContainsFunc(narrowed, func(r egressRules) bool { return !r.allows(addr, port) })
}

// told are the rules over addresses as a runner is told them.
func (r egressRules) told() runnerEgressRules {
	return runnerEgressRules{Rules: r.rules, Public: r.public}
}

// ruled keeps conn among the open ones, or closes it where the rules were narrowed or its address became the PC's while it was opened. The
// rules do not hold one to a login host.
func (e *egressProxy) ruled(conn net.Conn, to netip.AddrPort, login bool) (net.Conn, error) {
	c := &ruledConn{Conn: conn, proxy: e, to: to, login: login}
	e.mu.Lock()
	if e.open == nil {
		e.open = map[*ruledConn]struct{}{}
	}
	e.open[c] = struct{}{}
	e.mu.Unlock()
	if !login && !e.allows(to.Addr(), to.Port()) {
		_ = c.Close()
		return nil, fmt.Errorf("%w: %s", errRefused, to)
	}
	// The PC may have joined the address's network, or what it told may have run out, while it was dialled.
	if err := e.refusesPC(to.Addr()); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("%w: %s: %w", errRefused, to, err)
	}

	return c, nil
}

// startEgress serves the proxy on a Unix socket at path.
func startEgress(path string, rules egressRules, log *slog.Logger, network hostnet.Net) (*egressProxy, error) {
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	e := &egressProxy{rules: rules, listener: listener, log: log, net: network, closed: make(chan struct{}), pc: pcaddress.FromEnvironment()}
	if rules.pcTold {
		e.pc = e.pc.Required()
	}
	go e.followPC(time.Second)
	e.forward = &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) { r.Out.Host = r.In.Host },
		Transport: &http.Transport{
			DialContext:           e.dial,
			ResponseHeaderTimeout: 5 * time.Minute,
		},
		ErrorHandler: e.refuse,
	}
	if g := rules.gateway; g != nil {
		e.llm = &httputil.ReverseProxy{
			Rewrite: func(r *httputil.ProxyRequest) { r.Out.Host = egresssocket.LLMHost },
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", egresssocket.LLM(g.dir, g.bot))
				},
				// The gateway that serves the folder may be another by the next request, and the one
				// before ends once no connection to it is left.
				DisableKeepAlives:     true,
				ResponseHeaderTimeout: 5 * time.Minute,
			},
			ErrorHandler: e.refuse,
		}
		if g.trust != nil {
			go g.trust.follow(e.closed, g.dir, g.bot, log)
		}
	}
	e.server = &http.Server{Handler: e, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = e.server.Serve(listener) }()

	return e, nil
}

func (e *egressProxy) close() {
	e.closeOnce.Do(func() {
		close(e.closed)
		_ = e.server.Close()
	})
}

func (e *egressProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.IsAbs() && r.URL.Host == loginrenewal.Host && e.rules.renewing.host != "":
		w.WriteHeader(e.rules.renewing.answer())
	case r.Method == http.MethodConnect:
		e.connect(w, r)
	case r.URL.IsAbs() && r.URL.Scheme == "http" && e.llm != nil && isLLMHost(r.URL.Host):
		e.llm.ServeHTTP(w, r)
	case r.URL.IsAbs() && r.URL.Scheme == "http":
		held, err := e.rules.enterGitHub(r.URL.Hostname())
		if err != nil {
			e.refuse(w, r, err)
			return
		}
		e.forward.ServeHTTP(held.request(w, r))
	default:
		http.Error(w, "the egress proxy takes CONNECT or an absolute http URL", http.StatusBadRequest)
	}
}

// connect opens a tunnel to the request's host:port, when the rules allow it.
func (e *egressProxy) connect(w http.ResponseWriter, r *http.Request) {
	var renews *renewal
	if host, _, err := net.SplitHostPort(r.Host); err == nil && e.rules.renewing.host != "" && hostIn([]string{e.rules.renewing.host}, host) {
		renews = e.rules.renewing.begin()
		defer func() {
			if renews != nil {
				renews.forget()
			}
		}()
	}
	// Before the dial, so that the record is there before the first byte of the connection.
	held, err := e.rules.enterGitHub(hostOf(r.Host))
	if err != nil {
		e.refuse(w, r, err)
		return
	}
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
	host := r.Host
	sent := io.Writer(upstream)
	one := renews
	if renews != nil {
		sent, renews = renews.sends(upstream), nil
	}
	go func() {
		if one != nil {
			defer one.ended()
		}
		defer e.tunnels.Done()
		defer client.Close()
		defer upstream.Close()
		// A connection to GitHub carries no byte once its task's turn is over.
		end := func() {
			_ = client.Close()
			_ = upstream.Close()
		}
		through := &tunnelHold{}
		through.passage.Store(held)
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer closeWrite(upstream)
			from, err := e.asNamed(through, host, buffered)
			if err != nil {
				e.log.Info("egress refused", "destination", host, "reason", err)
				end()
				return
			}
			_, _ = io.Copy(through.writer(sent, end), from)
		}()
		_, _ = io.Copy(through.writer(client, end), upstream)
		closeWrite(client)
		<-done
	}()
}

// asNamed answers what the client of a tunnel to host sends, once a TLS greeting in it is found to ask for
// that host. One that asks for a name of GitHub's over a connection to another is cut. One that asks for none,
// or for another name that is not GitHub's, cannot be told from one to GitHub, and is held as one to it is. Where the
// proxy keeps no turns, and for a tunnel to an address, which is judged as it is, it answers client as it is.
func (e *egressProxy) asNamed(through *tunnelHold, host string, client io.Reader) (io.Reader, error) {
	name := strings.TrimSuffix(strings.ToLower(hostOf(host)), ".")
	if e.rules.turns == "" || isAddress(name) {
		return client, nil
	}
	g := greet(client)
	asked := strings.TrimSuffix(strings.ToLower(g.name), ".")
	switch {
	case !g.tls || asked == name:
	case asked != "" && toGitHub(asked):
		return nil, fmt.Errorf("%w: TLS asks for %q over a connection to %q", errRefused, asked, name)
	case through.passage.Load() == nil:
		held, err := e.rules.enter()
		if err != nil {
			return nil, err
		}
		through.passage.Store(held)
	}

	return g.all, nil
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

// refuse answers a destination the rules do not allow with 403, and any other failure with 502.
func (e *egressProxy) refuse(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, errRefused) {
		e.log.Info("egress refused", "destination", r.Host, "reason", err)
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	http.Error(w, err.Error(), http.StatusBadGateway)
}

// dial resolves address's host and connects to the first of its addresses the rules allow.
func (e *egressProxy) dial(ctx context.Context, _, address string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if e.rules.names != nil && !hostIn(e.rules.names, host) {
		return nil, fmt.Errorf("%w: %s", errRefused, address)
	}
	login := e.rules.loginHost(host)
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return nil, fmt.Errorf("port %q", portText)
	}
	// The gateway's list is read before the login hosts: a secret the owner bound for a host is put
	// in even where the engine's own sign-in list names the host, and a login host the gateway does
	// not serve is reached directly below.
	if g := e.rules.gateway; g != nil {
		serves, err := g.serves(host, uint16(port))
		if err != nil {
			return nil, err
		}
		if serves {
			// The workspace trusts the CA the gateway made for its Bot before the gateway opens TLS
			// for it: a secret given after the workspace started has its CA written since.
			if g.trust != nil {
				if err := g.trust.refresh(g.dir, g.bot); err != nil {
					e.log.Warn("the egress gateway's CA could not be given to the workspace", "error", err)
				}
			}
			return g.dial(ctx, net.JoinHostPort(strings.ToLower(strings.TrimSuffix(host, ".")), portText))
		}
	}
	var addrs []netip.Addr
	if addr, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{addr}
	} else if addrs, err = e.net.Lookup(ctx, host); err != nil {
		return nil, err
	}
	refused := true
	var last, pcs error
	for _, addr := range addrs {
		asLogin := login && loginAllows(addr, uint16(port))
		if !asLogin && !e.allows(addr, uint16(port)) {
			continue
		}
		if err := e.refusesPC(addr); err != nil {
			pcs = err
			continue
		}
		refused = false
		to := netip.AddrPortFrom(addr.Unmap(), uint16(port))
		conn, err := e.net.Dial(ctx, to)
		if err == nil {
			return e.ruled(conn, to, asLogin)
		}
		last = err
	}
	if refused && pcs != nil {
		return nil, fmt.Errorf("%w: %s: %w", errRefused, address, pcs)
	}
	if refused {
		return nil, fmt.Errorf("%w: %s", errRefused, address)
	}

	return nil, last
}

// isLLMHost reports whether an absolute http URL's host is the Bot's LLM listener's name, with no
// port or port 80.
func isLLMHost(host string) bool {
	name, port, err := net.SplitHostPort(host)
	if err != nil {
		return strings.EqualFold(host, egresssocket.LLMHost)
	}

	return strings.EqualFold(name, egresssocket.LLMHost) && port == "80"
}

// gatewayRoute is one Bot's way through the PC's egress gateway (bot ADR 0096 decision 5): the
// gateway's folder, where the Bot's sockets and the list of its destinations the gateway serves are
// (package egresssocket). The gateway resolves and checks a destination itself, refusing the PC's
// own and private addresses, and puts in a secret bound for it or tunnels it unopened (decision 6).
// The workspace trusts the CA the gateway makes for the Bot, which its TLS for a secret chains to.
type gatewayRoute struct {
	dir string
	bot string
	// trust, where set, is the workspace's file of trusted roots, the gateway's CA for the Bot among
	// them.
	trust *gatewayTrust
}

// serves reports whether the gateway serves the destination host:port for the Bot, as its list
// reads now: a list the desktop has not written serves nothing.
func (g *gatewayRoute) serves(host string, port uint16) (bool, error) {
	hosts, err := egresssocket.ReadHosts(g.dir, g.bot)
	if err != nil {
		return false, fmt.Errorf("the egress gateway's destinations: %w", err)
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	for _, h := range hosts {
		if destinationMatches(h, host, port) {
			return true, nil
		}
	}

	return false, nil
}

// destinationMatches reports whether host and port match d, a destination in the gateway's
// grammar: a name, or "*." and a domain, which takes the domain's subdomains alone, with an
// optional port, 443 where it names none.
func destinationMatches(d, host string, port uint16) bool {
	name, portText, hasPort := strings.Cut(d, ":")
	want := uint64(443)
	if hasPort {
		p, err := strconv.ParseUint(portText, 10, 16)
		if err != nil {
			return false
		}
		want = p
	}
	if uint64(port) != want {
		return false
	}

	return hostIn([]string{name}, host)
}

// dial opens a tunnel to address through the Bot's proxy socket: a CONNECT the gateway answers 200
// once it has connected, or refuses. A refusal of 403 is errRefused.
func (g *gatewayRoute) dial(ctx context.Context, address string) (net.Conn, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", egresssocket.Proxy(g.dir, g.bot))
	if err != nil {
		return nil, fmt.Errorf("the egress gateway: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: http.Header{}}
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, fmt.Errorf("the egress gateway: %w", err)
	}
	reader := bufio.NewReader(conn)
	resp, err := http.ReadResponse(reader, req)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("the egress gateway: %w", err)
	}
	_ = resp.Body.Close()
	_ = conn.SetDeadline(time.Time{})
	switch {
	case resp.StatusCode == http.StatusForbidden:
		conn.Close()
		return nil, fmt.Errorf("%w: %s, by the egress gateway", errRefused, address)
	case resp.StatusCode != http.StatusOK:
		conn.Close()
		return nil, fmt.Errorf("the egress gateway answered %s for %s", resp.Status, address)
	}

	return &bufferedConn{Conn: conn, reader: reader}, nil
}
