package siteaddress

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/lib/errorx"
)

const (
	// lookupLimit bounds the look-up of one name, and dialLimit the
	// connection to one address.
	lookupLimit = 5 * time.Second
	dialLimit   = 10 * time.Second
	// lookAtOnce is how many names are looked up at a time.
	lookAtOnce = 32
)

// Service is the names a bot's secrets and services go to, and the
// addresses the owner confirmed for each.
type Service interface {
	// Look looks every name up, keeps what waits for the owner, and
	// forgets the names in use no more. The first time of all it takes the
	// addresses the names answer as confirmed. A name that does not answer
	// stays as it is.
	Look(ctx context.Context) error
	// Check looks the names of sites up, and answers those with an address
	// the owner has yet to confirm, or none that can be. It keeps nothing.
	Check(ctx context.Context, sites []string) ([]Name, error)
	// Confirm has the name host go to addresses, and to none confirmed
	// before that is not among them. ErrAddress is one that cannot be
	// confirmed.
	Confirm(ctx context.Context, host string, addresses []netip.Addr) error
	// Told keeps that the owner was told what the first start took for the
	// name host.
	Told(ctx context.Context, host string) error
	// List answers every name with an address inside a network, in the
	// order of their hosts.
	List(ctx context.Context) ([]Name, error)
	// Inside says whether the name host may be reached inside a network
	// now: the owner confirmed its addresses, and none waits.
	Inside(ctx context.Context, host string) (bool, error)
	// DialContext connects to address, a host and a port, at an address
	// the host may go to, looked up here so that the address checked is
	// the one connected to.
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

type service struct {
	repository Repository
	// sites are the sites in use now.
	sites func(ctx context.Context) ([]string, error)
	// changed is told after what is kept changed.
	changed func(ctx context.Context)
	lookup  func(ctx context.Context, network, host string) ([]netip.Addr, error)
	dial    func(ctx context.Context, network, address string) (net.Conn, error)
	network func() (network, error)
	// step holds one reading and keeping of a name at a time. No name is
	// looked up and changed is not told while it is held.
	step sync.Mutex
}

// Option changes a Service.
type Option func(*service)

// WithChanged has changed told after what is kept changed.
func WithChanged(changed func(ctx context.Context)) Option {
	return func(s *service) { s.changed = changed }
}

// WithResolver looks names up with lookup.
func WithResolver(lookup func(ctx context.Context, network, host string) ([]netip.Addr, error)) Option {
	return func(s *service) { s.lookup = lookup }
}

// WithDial connects to an address with dial.
func WithDial(dial func(ctx context.Context, network, address string) (net.Conn, error)) Option {
	return func(s *service) { s.dial = dial }
}

// WithNetwork has this computer's own addresses, each with its network,
// be own.
func WithNetwork(own ...netip.Prefix) Option {
	return func(s *service) { s.network = func() (network, error) { return own, nil } }
}

// NewService returns the Service over repository of the names of the
// sites that sites answers.
func NewService(repository Repository, sites func(ctx context.Context) ([]string, error), opts ...Option) Service {
	s := &service{
		repository: repository, sites: sites, changed: func(context.Context) {},
		lookup: net.DefaultResolver.LookupNetIP, dial: (&net.Dialer{Timeout: dialLimit}).DialContext, network: ownNetwork,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Transport carries requests over the connections of s alone. It asks no
// proxy, which would choose the address in its place, and connects anew
// for each request, so that each is checked.
func Transport(s Service) http.RoundTripper {
	return &http.Transport{
		DialContext: s.DialContext, ForceAttemptHTTP2: true, DisableKeepAlives: true, TLSHandshakeTimeout: dialLimit,
	}
}

// answer is what a name answered, by what may be done with each address.
type answer struct {
	open, closed, barred []netip.Addr
}

// ask looks host up. An address the owner wrote as the site itself is
// its own answer, which needs no more confirmation.
func (s *service) ask(ctx context.Context, host string) (answer, error) {
	own, err := s.network()
	if err != nil {
		return answer{}, err
	}
	if literal, err := netip.ParseAddr(host); err == nil {
		literal = plain(literal)
		if own.classOf(literal) == barred {
			return answer{barred: []netip.Addr{literal}}, nil
		}
		return answer{open: []netip.Addr{literal}}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, lookupLimit)
	defer cancel()
	found, err := s.lookup(ctx, "ip", host)
	if err != nil {
		return answer{}, errorx.Wrap(ErrUnresolved, err.Error())
	}
	if len(found) == 0 {
		return answer{}, ErrUnresolved
	}
	var a answer
	for _, at := range found {
		at = at.WithZone("").Unmap()
		switch own.classOf(plain(at)) {
		case open:
			a.open = append(a.open, at)
		case closed:
			a.closed = append(a.closed, at)
		case barred:
			a.barred = append(a.barred, at)
		}
	}
	return a, nil
}

// judged is n as a has it: what waits is Found, or Barred where a holds
// nothing else.
func judged(n Name, a answer) Name {
	n.Found, n.Barred = nil, nil
	all := set(a.closed)
	if slices.ContainsFunc(all, func(at netip.Addr) bool { return !slices.Contains(n.Confirmed, at) }) {
		n.Found = all
	}
	if len(a.open)+len(all) == 0 {
		n.Barred = set(a.barred)
	}
	return n
}

// set is addresses as plain ones, sorted, each once.
func set(addresses []netip.Addr) []netip.Addr {
	var all []netip.Addr
	for _, a := range addresses {
		all = append(all, plain(a))
	}
	slices.SortFunc(all, netip.Addr.Compare)
	return slices.Compact(all)
}

// askAll looks hosts up together, and answers those that answered.
func (s *service) askAll(ctx context.Context, hosts []string) map[string]answer {
	var (
		mu      sync.Mutex
		asking  sync.WaitGroup
		answers = map[string]answer{}
		slots   = make(chan struct{}, lookAtOnce)
	)
	for _, host := range hosts {
		slots <- struct{}{}
		asking.Go(func() {
			defer func() { <-slots }()
			a, err := s.ask(ctx, host)
			if err != nil {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			answers[host] = a
		})
	}
	asking.Wait()
	return answers
}

// Look implements Service.
func (s *service) Look(ctx context.Context) error {
	hosts, err := s.hosts(ctx)
	if err != nil {
		return err
	}
	answers := s.askAll(ctx, hosts)
	if err := ctx.Err(); err != nil {
		return err
	}
	changed, err := s.keepAll(ctx, answers)
	if changed {
		s.changed(ctx)
	}
	return err
}

// hosts forgets the names in use no more, and answers those in use: each
// site that names one, and each name kept that is under a site of all
// the names under a domain.
func (s *service) hosts(ctx context.Context) ([]string, error) {
	s.step.Lock()
	defer s.step.Unlock()
	sites, err := s.sites(ctx)
	if err != nil {
		return nil, err
	}
	var hosts, domains []string
	for _, site := range sites {
		if host, under := Host(site); under {
			domains = append(domains, host)
		} else if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range kept {
		if slices.Contains(hosts, n.Host) {
			continue
		}
		if slices.ContainsFunc(domains, func(d string) bool { return strings.HasSuffix(n.Host, "."+d) }) {
			hosts = append(hosts, n.Host)
			continue
		}
		if err := s.repository.Keep(ctx, Name{Host: n.Host}); err != nil {
			return nil, err
		}
	}
	return hosts, nil
}

// keepAll keeps what answers say, and says whether that changed anything.
func (s *service) keepAll(ctx context.Context, answers map[string]answer) (bool, error) {
	s.step.Lock()
	defer s.step.Unlock()
	begun, err := s.repository.Begun(ctx)
	if err != nil {
		return false, err
	}
	var names []Name
	for host, a := range answers {
		was, err := s.repository.Get(ctx, host)
		if err != nil {
			return false, err
		}
		now := was
		if closed := set(a.closed); !begun && len(was.Confirmed) == 0 && len(closed) > 0 {
			now.Confirmed, now.Taken = closed, true
		}
		if now = judged(now, a); !now.equal(was) {
			names = append(names, now)
		}
	}
	if !begun {
		return true, s.repository.Begin(ctx, names...)
	}
	if len(names) == 0 {
		return false, nil
	}
	return true, s.repository.Keep(ctx, names...)
}

// Check implements Service.
func (s *service) Check(ctx context.Context, sites []string) ([]Name, error) {
	var hosts []string
	for _, site := range sites {
		if host, under := Host(site); !under && !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	answers := s.askAll(ctx, hosts)
	names := []Name{}
	for _, host := range hosts {
		a, ok := answers[host]
		if !ok {
			continue
		}
		n, err := s.repository.Get(ctx, host)
		if err != nil {
			return nil, err
		}
		if n = judged(n, a); len(n.Found)+len(n.Barred) > 0 {
			names = append(names, n)
		}
	}
	return names, nil
}

// Confirm implements Service.
func (s *service) Confirm(ctx context.Context, host string, addresses []netip.Addr) error {
	own, err := s.network()
	if err != nil {
		return err
	}
	confirmed := set(addresses)
	if len(confirmed) == 0 || slices.ContainsFunc(confirmed, func(a netip.Addr) bool { return own.classOf(a) != closed }) {
		return ErrAddress
	}
	host, _ = Host(host)
	return s.change(ctx, host, func(n *Name) {
		n.Confirmed, n.Barred, n.Taken = confirmed, nil, false
		// One the name began to answer since the owner read them waits on.
		if !slices.ContainsFunc(n.Found, func(a netip.Addr) bool { return !slices.Contains(confirmed, a) }) {
			n.Found = nil
		}
	})
}

// Told implements Service.
func (s *service) Told(ctx context.Context, host string) error {
	return s.change(ctx, host, func(n *Name) { n.Taken = false })
}

// change keeps the name host as do leaves it.
func (s *service) change(ctx context.Context, host string, do func(*Name)) error {
	changed, err := func() (bool, error) {
		s.step.Lock()
		defer s.step.Unlock()
		was, err := s.repository.Get(ctx, host)
		if err != nil {
			return false, err
		}
		now := was
		if do(&now); now.equal(was) {
			return false, nil
		}
		return true, s.repository.Keep(ctx, now)
	}()
	if changed && err == nil {
		s.changed(ctx)
	}
	return err
}

// List implements Service.
func (s *service) List(ctx context.Context) ([]Name, error) { return s.repository.List(ctx) }

// Inside implements Service.
func (s *service) Inside(ctx context.Context, host string) (bool, error) {
	n, err := s.repository.Get(ctx, host)
	return err == nil && len(n.Confirmed) > 0 && len(n.Found)+len(n.Barred) == 0, err
}

// DialContext implements Service.
func (s *service) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errorx.Wrap(err, "connect to "+address)
	}
	host, _ = Host(host)
	a, err := s.ask(ctx, host)
	if err != nil {
		return nil, err
	}
	var n Name
	if err := s.change(ctx, host, func(kept *Name) { *kept = judged(*kept, a); n = *kept }); err != nil {
		return nil, err
	}
	to := slices.Clone(a.open)
	for _, at := range a.closed {
		if slices.Contains(n.Confirmed, plain(at)) {
			to = append(to, at)
		}
	}
	err = ErrBarred
	if len(n.Found) > 0 {
		err = ErrWaiting
	}
	for _, at := range to {
		var conn net.Conn
		if conn, err = s.dial(ctx, network, net.JoinHostPort(at.String(), port)); err == nil {
			return conn, nil
		}
	}
	return nil, err
}
