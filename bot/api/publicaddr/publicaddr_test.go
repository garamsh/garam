package publicaddr_test

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/bot/api/publicaddr"
)

func TestIs_RefusesEveryAddressNoPublicServerIsAt(t *testing.T) {
	own := netip.MustParsePrefix("34.118.224.0/20")
	tests := []struct {
		name    string
		address string
	}{
		{"loopback", "127.0.0.1"},
		{"IPv6 loopback", "::1"},
		{"unspecified", "0.0.0.0"},
		{"IPv6 unspecified", "::"},
		{"this network", "0.1.2.3"},
		{"private", "10.1.2.3"},
		{"private, 172.16/12", "172.31.255.254"},
		{"private, 192.168/16", "192.168.1.1"},
		{"unique local", "fd00:ec2::254"},
		{"link-local", "169.254.169.254"},
		{"IPv6 link-local with a zone", "fe80::1%eth0"},
		{"multicast", "224.0.0.1"},
		{"IPv6 multicast", "ff02::1"},
		{"broadcast", "255.255.255.255"},
		{"shared address space", "100.64.0.1"},
		{"IETF protocol assignments", "192.0.0.8"},
		{"documentation", "192.0.2.1"},
		{"documentation, 198.51.100/24", "198.51.100.7"},
		{"documentation, 203.0.113/24", "203.0.113.5"},
		{"the 6to4 relay anycast", "192.88.99.1"},
		{"benchmarking", "198.18.0.1"},
		{"reserved", "240.0.0.1"},
		{"discard-only", "100::1"},
		{"IPv6 benchmarking", "2001:2::1"},
		{"ORCHID", "2001:10::1"},
		{"ORCHIDv2", "2001:20::1"},
		{"dummy", "100:0:0:1::1"},
		{"IPv6 protocol assignments, the first", "2001::"},
		{"IPv6 protocol assignments, the last", "2001:1ff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"IPv6 documentation", "2001:db8::1"},
		{"IPv6 documentation, 3fff::/20, the last", "3fff:fff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"segment routing, the first", "5f00::"},
		{"segment routing, the last", "5f00:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"site-local", "fec0::1"},
		{"Teredo", "2001:0:4136:e378:8000:63bf:3fff:fdd2"},
		{"6to4 of a private address", "2002:a00:1::1"},
		{"6to4 of a public address", "2002:5db8:d70e::1"},
		{"mapped private", "::ffff:10.0.0.1"},
		{"mapped link-local", "::ffff:169.254.169.254"},
		{"NAT64 of a private address", "64:ff9b::a00:1"},
		{"NAT64 of loopback", "64:ff9b::7f00:1"},
		{"NAT64 of link-local", "64:ff9b::a9fe:a9fe"},
		{"local-use NAT64 of link-local", "64:ff9b:1::a9fe:a9fe"},
		{"local-use NAT64 of a public address", "64:ff9b:1:abcd::5db8:d70e"},
		{"past NAT64's well-known prefix", "64:ff9b::1:808:808"},
		{"IPv4-compatible loopback", "::7f00:1"},
		{"IPv4-compatible of a public address", "::808:808"},
		{"Azure's host service", "168.63.129.16"},
		{"the last below global unicast", "1fff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"},
		{"the first above global unicast", "4000::"},
		{"unassigned, above it", "8000::1"},
		{"one of own", "34.118.230.1"},
		{"NAT64 of one of own", "64:ff9b::2276:e601"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.False(t, publicaddr.Is(netip.MustParseAddr(tt.address), own), tt.address)
		})
	}
	assert.False(t, publicaddr.Is(netip.Addr{}), "the zero address")
}

// The control: what is public is held public, so the refusals above are the ranges' and not the
// function's refusing everything, and an embedding IPv6 form is read for the address it embeds rather
// than refused for its prefix.
func TestIs_HoldsAPublicAddressPublicInEveryForm(t *testing.T) {
	for _, address := range []string{
		"8.8.8.8", "93.184.215.14", "172.32.0.1", "100.128.0.1", "198.20.0.1", "2606:4700::1111",
		// The neighbours of the IPv6 ranges refused.
		"2000::", "2001:200::", "2001:db7:ffff::", "3fff:1000::", "3fff:ffff::", "168.63.129.15", "168.63.129.17",
		"::ffff:8.8.8.8", "64:ff9b::808:808",
	} {
		assert.True(t, publicaddr.Is(netip.MustParseAddr(address), netip.MustParsePrefix("34.118.224.0/20")), address)
	}
}

// Refused covers what netip calls not global unicast or private, so a packet filter that takes the
// list as it stands refuses at least what the predicates refuse: each /16 of IPv4 at both its ends,
// and IPv6's ranges at theirs.
func TestRefused_CoversWhatIsNotGlobalUnicastOrIsPrivate(t *testing.T) {
	var addresses []netip.Addr
	for hi := range 256 {
		for lo := range 256 {
			addresses = append(addresses,
				netip.AddrFrom4([4]byte{byte(hi), byte(lo), 0, 0}),
				netip.AddrFrom4([4]byte{byte(hi), byte(lo), 255, 255}))
		}
	}
	for _, s := range []string{
		"::", "::1", "fe80::", "febf:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "fc00::", "fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",
		"ff00::", "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff",
	} {
		addresses = append(addresses, netip.MustParseAddr(s))
	}
	covered := func(a netip.Addr) bool {
		for _, p := range publicaddr.Refused {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	checked := 0
	for _, a := range addresses {
		if a.IsGlobalUnicast() && !a.IsPrivate() {
			continue
		}
		checked++
		assert.True(t, covered(a), "%s is not global unicast or is private, and no range of Refused holds it", a)
	}
	assert.Greater(t, checked, 1000, "the sweep reached the predicates' ranges")
}
