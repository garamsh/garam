package siteaddress

import (
	"context"
	"errors"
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
	// dialStagger is how long after one address the next is tried beside
	// it, as net.Dialer has it.
	dialStagger = 300 * time.Millisecond
	// maxWaiting bounds the names under one site of all the names under a
	// domain that wait for the owner.
	maxWaiting = 8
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
	// turn counts the look-ups and what the owner confirmed, and kept is
	// the turn of what is kept of each name: a look-up that began before
	// it says nothing of the name now. step guards both.
	turn int
	kept map[string]int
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
		repository: repository, sites: sites, changed: func(context.Context) {}, kept: map[string]int{},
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
	hosts, turn, err := s.hosts(ctx)
	if err != nil {
		return err
	}
	answers := s.askAll(ctx, hosts)
	if err := ctx.Err(); err != nil {
		return err
	}
	changed, err := s.keepAll(ctx, answers, turn)
	if changed {
		s.changed(ctx)
	}
	return err
}

// hosts forgets the names in use no more, and answers those in use: each
// site that names one, and each name kept that is under a site of all
// the names under a domain. They are looked up in the turn it answers.
func (s *service) hosts(ctx context.Context) ([]string, int, error) {
	s.step.Lock()
	defer s.step.Unlock()
	hosts, domains, err := s.inUse(ctx)
	if err != nil {
		return nil, 0, err
	}
	kept, err := s.repository.List(ctx)
	if err != nil {
		return nil, 0, err
	}
	for _, n := range kept {
		if slices.Contains(hosts, n.Host) {
			continue
		}
		if slices.ContainsFunc(domains, func(d string) bool { return isUnder(n.Host, d) }) {
			hosts = append(hosts, n.Host)
			continue
		}
		if err := s.repository.Keep(ctx, Name{Host: n.Host}); err != nil {
			return nil, 0, err
		}
		delete(s.kept, n.Host)
	}
	s.turn++
	return hosts, s.turn, nil
}

// inUse are the names the sites in use now name, and the domains they
// name all the names under.
func (s *service) inUse(ctx context.Context) (hosts, domains []string, err error) {
	sites, err := s.sites(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, site := range sites {
		all := &hosts
		host, under := Host(site)
		if under {
			all = &domains
		}
		if !slices.Contains(*all, host) {
			*all = append(*all, host)
		}
	}
	return hosts, domains, nil
}

func isUnder(host, domain string) bool { return strings.HasSuffix(host, "."+domain) }

// room says whether next, a name nothing is kept of, may be kept: a site
// names it, or it is under one with fewer than maxWaiting that wait. A
// bot chooses the names under such a site. Those the owner can confirm
// and those they cannot are counted apart, so that the second, which no
// answer clears, never keep the first from being asked. s.step is held.
func (s *service) room(ctx context.Context, next Name) (bool, error) {
	hosts, domains, err := s.inUse(ctx)
	if err != nil || slices.Contains(hosts, next.Host) {
		return err == nil, err
	}
	names, err := s.repository.List(ctx)
	if err != nil {
		return false, err
	}
	for _, d := range domains {
		if !isUnder(next.Host, d) {
			continue
		}
		waiting := 0
		for _, n := range names {
			if n.waits() && isUnder(n.Host, d) && !slices.Contains(hosts, n.Host) &&
				(len(n.Found) > 0) == (len(next.Found) > 0) {
				waiting++
			}
		}
		if waiting < maxWaiting {
			return true, nil
		}
	}
	return false, nil
}

// keepAll keeps what answers, looked up in turn, say, and says whether
// that changed anything.
func (s *service) keepAll(ctx context.Context, answers map[string]answer, turn int) (bool, error) {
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
		now, first := was, !begun && len(was.Confirmed) == 0
		if s.kept[host] > turn && !first {
			continue
		}
		if closed := set(a.closed); first && len(closed) > 0 {
			now.Confirmed, now.Taken = closed, true
		}
		if now = judged(now, a); !now.equal(was) {
			names = append(names, now)
		}
		if !was.empty() || !now.empty() {
			s.kept[host] = max(turn, s.kept[host])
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
		s.turn++
		s.kept[host] = s.turn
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

// met is the name host as a request's own look-up in turn found it, and
// keeps it so, unless what is kept is newer. full says that it waits and
// there is no room to keep it.
func (s *service) met(ctx context.Context, host string, a answer, turn int) (n Name, full bool, err error) {
	var failed error
	err = s.change(ctx, host, func(kept *Name) {
		was := *kept
		n = judged(was, a)
		if s.kept[host] > turn {
			return
		}
		if was.empty() && !n.empty() {
			var room bool
			if room, failed = s.room(ctx, n); !room {
				full = true
				return
			}
		}
		if *kept = n; !was.empty() || !n.empty() {
			s.kept[host] = turn
		}
	})
	return n, full, errors.Join(err, failed)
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
	s.step.Lock()
	s.turn++
	turn := s.turn
	s.step.Unlock()
	a, err := s.ask(ctx, host)
	if err != nil {
		return nil, err
	}
	n, full, err := s.met(ctx, host, a, turn)
	if err != nil {
		return nil, err
	}
	to := slices.Clone(a.open)
	for _, at := range a.closed {
		if slices.Contains(n.Confirmed, plain(at)) {
			to = append(to, at)
		}
	}
	switch {
	case len(to) > 0:
		return s.dialAny(ctx, network, to, port)
	case len(n.Found) == 0:
		return nil, ErrBarred
	case full:
		return nil, ErrFull
	}
	return nil, ErrWaiting
}

// dialAny connects to whichever of to answers first. Each is tried
// dialStagger after the one before, or once one failed, and it answers
// the first failure where none answers.
func (s *service) dialAny(ctx context.Context, network string, to []netip.Addr, port string) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type dialed struct {
		conn net.Conn
		err  error
	}
	answers := make(chan dialed)
	over := make(chan struct{})
	defer close(over)
	var first error
	next := time.NewTimer(0)
	defer next.Stop()
	for tried, failed := 0, 0; ; {
		select {
		case <-next.C:
			if tried == len(to) {
				continue
			}
			address := net.JoinHostPort(to[tried].String(), port)
			tried++
			next.Reset(dialStagger)
			go func() {
				conn, err := s.dial(ctx, network, address)
				select {
				case answers <- dialed{conn: conn, err: err}:
				case <-over:
					if err == nil {
						_ = conn.Close()
					}
				}
			}()
		case d := <-answers:
			if d.err == nil {
				return d.conn, nil
			}
			if first == nil {
				first = d.err
			}
			if failed++; failed == len(to) {
				return nil, first
			}
			next.Reset(0)
		}
	}
}
