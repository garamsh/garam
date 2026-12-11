package hostworkspace

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

func errorsIs(err, target error) bool { return errors.Is(err, target) }

// TestEgressRules_Allows holds what the proxy lets a workspace reach (NET-1).
func TestEgressRules_Allows(t *testing.T) {
	rule := v1alpha1.EgressRule{
		Prefix:   netip.MustParsePrefix("192.0.2.0/24"),
		Protocol: v1alpha1.ProtocolTCP,
		Ports:    []v1alpha1.PortRange{{First: 443, Last: 443}},
	}
	udp := v1alpha1.EgressRule{Prefix: netip.MustParsePrefix("198.51.100.0/24"), Protocol: v1alpha1.ProtocolUDP}
	cases := []struct {
		name  string
		rules egressRules
		addr  string
		port  uint16
		want  bool
	}{
		{"a rule's prefix and port", newEgressRules([]v1alpha1.EgressRule{rule}, false), "192.0.2.7", 443, true},
		{"a rule's prefix as a mapped address", newEgressRules([]v1alpha1.EgressRule{rule}, false), "::ffff:192.0.2.7", 443, true},
		{"a rule's prefix on another port", newEgressRules([]v1alpha1.EgressRule{rule}, false), "192.0.2.7", 80, false},
		{"outside every rule", newEgressRules([]v1alpha1.EgressRule{rule}, false), "203.0.113.1", 443, false},
		{"a UDP rule lets no TCP out", newEgressRules([]v1alpha1.EgressRule{udp}, false), "198.51.100.1", 53, false},
		{"rules hold over the public network", newEgressRules([]v1alpha1.EgressRule{rule}, true), "8.8.8.8", 443, false},
		{"no rule and no public network", newEgressRules(nil, false), "8.8.8.8", 443, false},
		{"public", newEgressRules(nil, true), "8.8.8.8", 443, true},
		{"public IPv6", newEgressRules(nil, true), "2001:4860:4860::8888", 443, true},
		{"private", newEgressRules(nil, true), "10.1.2.3", 443, false},
		{"private as a mapped address", newEgressRules(nil, true), "::ffff:192.168.1.1", 443, false},
		{"shared address space", newEgressRules(nil, true), "100.64.0.1", 443, false},
		{"cloud metadata", newEgressRules(nil, true), "169.254.169.254", 80, false},
		{"unique local", newEgressRules(nil, true), "fd00:ec2::254", 80, false},
		{"loopback", newEgressRules(nil, true), "127.0.0.1", 80, false},
		{"IPv6 link-local", newEgressRules(nil, true), "fe80::1", 80, false},
	}
	for _, c := range cases {
		if got := c.rules.allows(netip.MustParseAddr(c.addr), c.port); got != c.want {
			t.Errorf("%s: allows(%s, %d) = %t, want %t", c.name, c.addr, c.port, got, c.want)
		}
	}
}

// TestEgressRules_Hosts holds what a Command's host names let it reach: a listed name or a
// subdomain of a "*." domain, on port 443 at a public address alone.
func TestEgressRules_Hosts(t *testing.T) {
	rules := hostRules([]string{"claude.ai", "*.anthropic.com"})
	names := []struct {
		host string
		want bool
	}{
		{"claude.ai", true},
		{"CLAUDE.AI.", true},
		{"api.anthropic.com", true},
		{"a.b.anthropic.com", true},
		{"anthropic.com", false},
		{"evilanthropic.com", false},
		{"anthropic.com.evil.example", false},
		{"www.claude.ai", false},
		{"160.79.104.10", false},
	}
	for _, c := range names {
		if got := rules.allowsHost(c.host); got != c.want {
			t.Errorf("allowsHost(%q) = %t, want %t", c.host, got, c.want)
		}
	}
	if !newEgressRules(nil, true).allowsHost("anything.example") {
		t.Error("rules with no host names refuse a name; the addresses should decide")
	}
	addrs := []struct {
		addr string
		port uint16
		want bool
	}{
		{"160.79.104.10", 443, true},
		{"160.79.104.10", 80, false},
		{"10.0.0.1", 443, false},
		{"127.0.0.1", 443, false},
		{"169.254.169.254", 443, false},
	}
	for _, c := range addrs {
		if got := rules.allows(netip.MustParseAddr(c.addr), c.port); got != c.want {
			t.Errorf("allows(%s, %d) = %t, want %t", c.addr, c.port, got, c.want)
		}
	}
}

// TestEgressRules_RefusesWhatIsNoPublicServers holds a rule-less workspace on the public network,
// and a Command's host names, to publicaddr's rule: netip calls each of these addresses global
// unicast and not private, and the daemon and the tool proxy refuse each.
func TestEgressRules_RefusesWhatIsNoPublicServers(t *testing.T) {
	for name, rules := range map[string]egressRules{
		"a rule-less workspace": newEgressRules(nil, true),
		"a Command's hosts":     hostRules([]string{"claude.ai"}),
	} {
		for _, addr := range []string{
			"240.0.0.1",      // reserved
			"198.18.0.1",     // benchmarking
			"192.0.0.8",      // IETF protocol assignments
			"192.0.2.1",      // documentation
			"64:ff9b::a00:1", // NAT64 of 10.0.0.1
			"2002:a00:1::1",  // 6to4 of 10.0.0.1
		} {
			if rules.allows(netip.MustParseAddr(addr), 443) {
				t.Errorf("%s: allows(%s, 443), want refused", name, addr)
			}
		}
		// The control: a public address passes, in IPv4 and as NAT64 embeds it, so the refusals are
		// the ranges' own.
		for _, addr := range []string{"8.8.8.8", "64:ff9b::808:808"} {
			if !rules.allows(netip.MustParseAddr(addr), 443) {
				t.Errorf("%s: allows(%s, 443) = false, want true", name, addr)
			}
		}
	}
}
