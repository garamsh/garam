package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/publicaddr"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// ConditionEgressNarrowed is the Bot condition the daemon writes for a Bot that declares
// permissions.egress and has a workspace from the daemon's provider: whether its workspace reaches
// exactly the hosts the Bot declares.
const ConditionEgressNarrowed = "EgressNarrowed"

// The reasons of ConditionEgressNarrowed.
const (
	// reasonHostsEnforced: the workspace reaches the hosts the Bot declares, which the place's rule
	// allows.
	reasonHostsEnforced = "HostsEnforced"
	// reasonNoNetwork: the place's network is off, so the workspace reaches nothing, narrower than
	// the hosts the Bot declares.
	reasonNoNetwork = "NoNetwork"
	// reasonNoAllowedHosts: every host the Bot declares is outside the place's rule, so the daemon
	// acquires no workspace rather than give it a network wider than the Bot declared.
	reasonNoAllowedHosts = "NoAllowedHosts"
	// reasonResolutionFailed: a declared host does not resolve, so the daemon cannot tell what the
	// workspace may reach. It acquires no workspace and retries.
	reasonResolutionFailed = "ResolutionFailed"
)

// egressTimeout bounds one host's resolution.
const egressTimeout = 5 * time.Second

// The backoff before a failed resolution is retried: the first wait, doubling with each consecutive
// failure up to the cap, so a resolver that is down is not hammered and one that comes back is
// retried.
const (
	egressBackoffFirst = 5 * time.Second
	egressBackoffMax   = 5 * time.Minute
)

// egressEntry is one Bot's resolved egress, kept so that the condition and acquire answer from one
// resolution. failed names the hosts that did not resolve, and retryAt is when to try them again.
type egressEntry struct {
	hosts    []string
	rules    []workspace.EgressRule
	dropped  []string
	failed   []string
	err      error
	attempts int
	retryAt  time.Time
	// pc are the PC's addresses it was resolved with.
	pc []netip.Prefix
}

// stands reports whether the entry is still what hosts resolve to at now: one that failed is until its
// backoff has passed, one that left a host out, which could be for an address of the PC's networks, until
// the PC has others, and one with an address that is in a network of the PC's by now is not.
func (e egressEntry) stands(hosts []string, now time.Time, pcs func() ([]netip.Prefix, error)) bool {
	switch {
	case !slices.Equal(e.hosts, hosts):
		return false
	case len(e.failed) > 0:
		return now.Before(e.retryAt)
	}
	pc, err := pcs()
	if err != nil || slices.Equal(pc, e.pc) {
		return true
	}

	return len(e.dropped) == 0 && !slices.ContainsFunc(e.rules, func(r workspace.EgressRule) bool { return !placeAllows(r.Prefix.Addr(), pc) })
}

// attemptsFor are the resolutions of hosts that failed one after another.
func (e egressEntry) attemptsFor(hosts []string) int {
	if !slices.Equal(e.hosts, hosts) {
		return 0
	}

	return e.attempts
}

// egressResolver answers a declared egress host's addresses, the place's own resolver where the
// daemon names none.
func (s *service) egressResolver() func(string) ([]netip.Addr, error) {
	if s.opts.EgressResolver != nil {
		return s.opts.EgressResolver
	}

	return defaultEgressResolver
}

// defaultEgressResolver is the place's resolver: the host's own, bounded by egressTimeout.
func defaultEgressResolver(host string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(context.Background(), egressTimeout)
	defer cancel()

	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// egressLocked is the resolved egress of a Bot, from the cache or made now, keyed by the hosts the
// Bot declares so a declaration that changes resolves again. The resolution is what the daemon's
// caller does per NET-1: a host name is the caller's to resolve into interface 3's prefixes. A
// resolution that failed is not kept as one: it is retried once its backoff has passed.
// prepareEgress resolves a Bot's declaration off this lock, so this reaches the network under it
// only for a Bot that no write prepared. s.mu is held.
func (s *service) egressLocked(bot *declaration.Bot) egressEntry {
	hosts := egressHosts(bot.Spec.Permissions.Egress)
	previous := 0
	if held, ok := s.egress[bot.Name]; ok {
		if held.stands(hosts, s.opts.Now(), s.pcAddresses) {
			return held
		}
		previous = held.attemptsFor(hosts)
	}
	entry := s.resolveEntry(bot.Spec.Permissions.Egress, previous)
	s.egress[bot.Name] = entry

	return entry
}

// prepareEgress resolves the egress hosts a Bot body declares before the service lock is taken, so
// writeStatus reaches the network with the lock held only for a Bot no write prepared. A body that
// is no Bot, a place whose network is off, or a resolution still within its backoff leaves the
// cache as it is.
func (s *service) prepareEgress(name string, body []byte) {
	if !s.opts.WorkspaceNetwork {
		return
	}
	var bot struct {
		Spec struct {
			Permissions struct {
				Egress []declaration.EgressPermission `json:"egress"`
			} `json:"permissions"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(body, &bot); err != nil {
		return
	}
	egress := bot.Spec.Permissions.Egress
	hosts := egressHosts(egress)
	previous := 0
	s.mu.Lock()
	held, ok := s.egress[name]
	s.mu.Unlock()
	if ok {
		if held.stands(hosts, s.opts.Now(), s.pcAddresses) {
			return
		}
		previous = held.attemptsFor(hosts)
	}
	entry := s.resolveEntry(egress, previous)
	s.mu.Lock()
	s.egress[name] = entry
	s.mu.Unlock()
}

// resolveEntry resolves a declaration, scheduling the retry of a failure.
func (s *service) resolveEntry(egress []declaration.EgressPermission, previous int) egressEntry {
	entry := egressEntry{hosts: egressHosts(egress)}
	entry.pc, entry.err = s.pcAddresses()
	if entry.err != nil {
		entry.failed = entry.hosts
	} else {
		entry.rules, entry.dropped, entry.failed, entry.err = s.resolveEgress(egress, entry.pc)
	}
	if len(entry.failed) == 0 {
		return entry
	}
	entry.attempts = previous + 1
	entry.retryAt = s.opts.Now().Add(egressBackoff(entry.attempts))
	s.log.Warn("the daemon cannot resolve a Bot's egress", "hosts", entry.failed, "error", entry.err, "retry", egressBackoff(entry.attempts))

	return entry
}

// egressBackoff is the wait before the attempts-th retry of a failed resolution.
func egressBackoff(attempts int) time.Duration {
	wait := egressBackoffFirst
	for i := 1; i < attempts; i++ {
		wait *= 2
		if wait >= egressBackoffMax {
			return egressBackoffMax
		}
	}

	return wait
}

// egressHosts is the declared hosts of a Bot, as the key a resolution is cached under.
func egressHosts(egress []declaration.EgressPermission) []string {
	hosts := make([]string, 0, len(egress))
	for _, e := range egress {
		hosts = append(hosts, e.Host)
	}

	return hosts
}

// resolveEgress resolves each declared host and keeps only the addresses the place's rule allows,
// answering one rule per kept address (TCP, every port), the hosts that yielded none, with why where
// it is for the PC's networks, and the hosts that did not resolve. pc are the PC's addresses, which are refused with their networks.
func (s *service) resolveEgress(egress []declaration.EgressPermission, pc []netip.Prefix) ([]workspace.EgressRule, []string, []string, error) {
	resolve := s.egressResolver()
	var rules []workspace.EgressRule
	var dropped, failed []string
	var firstErr error
	for _, e := range egress {
		addresses, err := resolve(e.Host)
		if err != nil {
			failed = append(failed, e.Host)
			if firstErr == nil {
				firstErr = fmt.Errorf("resolve egress host %s: %w", e.Host, err)
			}
			continue
		}
		kept, ofPC := 0, false
		for _, address := range addresses {
			// Go answers an IPv4 address of /etc/hosts in its IPv6 form.
			address = address.Unmap()
			prefix := netip.PrefixFrom(address, address.BitLen())
			ofPC = ofPC || placeAllows(address, nil) && !placeAllows(address, pc)
			if !placeAllows(address, pc) || slices.ContainsFunc(rules, func(r workspace.EgressRule) bool { return r.Prefix == prefix }) {
				continue
			}
			rules = append(rules, workspace.EgressRule{Prefix: prefix, Protocol: workspace.ProtocolTCP})
			kept++
		}
		switch {
		case kept > 0:
		case ofPC:
			dropped = append(dropped, e.Host+" (an address of this PC or of a network it is on)")
		default:
			dropped = append(dropped, e.Host)
		}
	}

	return rules, dropped, failed, firstErr
}

// placeAllows reports whether the place's rule lets a workspace reach addr: a public IPv4 address
// (publicaddr.Is) that is none of the PC's own and in none of their networks, pc. IPv6 is outside the rule whole: the place has no
// IPv6 rule, as the container provider's filter refuses every IPv6 destination.
func placeAllows(addr netip.Addr, pc []netip.Prefix) bool {
	return addr.Is4() && publicaddr.Is(addr) && !pcaddress.LeadsInto(pc, addr)
}

// pcAddresses are the PC's IPv4 addresses now, which are all that placeAllows asks for, each with its network's
// prefix length: those of this machine and, in a Linux of garam's own, those told of the PC around it.
func (s *service) pcAddresses() ([]netip.Prefix, error) {
	told, err := pcaddress.FromEnvironment().Networks()
	if err != nil {
		return nil, err
	}
	read := s.opts.HostAddresses
	if read == nil {
		read = pcaddress.Here
	}
	here, err := read()
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(slices.Concat(told, here), func(p netip.Prefix) bool { return !p.Addr().Is4() }), nil
}

// egressConditionLocked is the Bot's EgressNarrowed condition, and whether the daemon writes one:
// only a Bot that declares permissions.egress and has a workspace from the daemon's provider has an
// egress to report. s.mu is held.
func (s *service) egressConditionLocked(bot *declaration.Bot) (metav1.Condition, bool) {
	if len(bot.Spec.Permissions.Egress) == 0 || !s.hasWorkspaceLocked(bot) {
		return metav1.Condition{}, false
	}
	condition := metav1.Condition{Type: ConditionEgressNarrowed, ObservedGeneration: bot.Generation}
	if !s.opts.WorkspaceNetwork {
		condition.Status, condition.Reason = metav1.ConditionFalse, reasonNoNetwork
		condition.Message = "the place's network is off, so the workspace reaches nothing"

		return condition, true
	}
	entry := s.egressLocked(bot)
	switch {
	case len(entry.failed) > 0:
		condition.Status, condition.Reason = metav1.ConditionFalse, reasonResolutionFailed
		condition.Message = "the daemon cannot resolve: " + strings.Join(entry.failed, ", ")
	case len(entry.rules) == 0:
		condition.Status, condition.Reason = metav1.ConditionFalse, reasonNoAllowedHosts
		condition.Message = "no declared host is allowed: " + strings.Join(entry.dropped, ", ")
	default:
		condition.Status, condition.Reason = metav1.ConditionTrue, reasonHostsEnforced
		if len(entry.dropped) == 0 {
			condition.Message = "every declared host is allowed"
		} else {
			condition.Message = "outside the place's rule, so not allowed: " + strings.Join(entry.dropped, ", ")
		}
	}
	if s.egressRemade[bot.Name] {
		condition.Message += "; the workspace was remade for the change, and its data went with the old one"
	}

	return condition, true
}

// SetEgressRemade records that the Bot's workspace was deleted and made again to change its egress,
// so its EgressNarrowed condition says so. The data went with the old workspace: only the providers
// that refuse a replacement keeping it (a naru Machine) reach this, interface 3 LIFE-7 keeping the
// data everywhere else (ADR 0091).
func (s *service) SetEgressRemade(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return
	}
	s.egressRemade[name] = true
	s.writeStatus(o)
}

// EgressRules resolves the egress hosts the Bot name declares to interface 3 rules, keeping only the
// addresses the place's rule allows (NET-1), and answers the hosts that did not resolve. It is what
// acquire writes into the workspace's spec.
func (s *service) EgressRules(name string) ([]workspace.EgressRule, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.objects[v1alpha1.KindBot+"/"+name]
	if !ok {
		return nil, nil, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	bot, ok := o.value.(*declaration.Bot)
	if !ok {
		return nil, nil, fmt.Errorf("%w: no Bot %s", ErrNotFound, name)
	}
	entry := s.egressLocked(bot)

	return entry.rules, entry.failed, nil
}
