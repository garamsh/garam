// Package publicaddr decides whether an address is a public destination: the one rule by which a
// workspace's egress (interface 3's NET-1) and a tool proxy's dial (interface 8's SEC-4) refuse an
// address no public server is at. It is no interface of its own, and states no requirement: each
// interface's specification states what it refuses, and this package is what their implementations
// in this repository decide it with.
package publicaddr

import "net/netip"

// Refused are the ranges no public server is at: what is not global unicast (unspecified, loopback,
// link-local, multicast and broadcast), what is private, the ranges of IANA's special-purpose
// registries that are no public server's, IPv6's deprecated site-local, and the 6to4 and Teredo
// relays, whose IPv4 end a caller cannot check. A packet filter that cannot read an IPv4 address
// embedded in IPv6 takes this list as it stands.
var Refused = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),       // this network
	netip.MustParsePrefix("10.0.0.0/8"),      // private
	netip.MustParsePrefix("100.64.0.0/10"),   // shared address space
	netip.MustParsePrefix("127.0.0.0/8"),     // loopback
	netip.MustParsePrefix("169.254.0.0/16"),  // link-local, the cloud metadata services among them
	netip.MustParsePrefix("172.16.0.0/12"),   // private
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),    // documentation
	netip.MustParsePrefix("192.88.99.0/24"),  // the deprecated 6to4 relay anycast
	netip.MustParsePrefix("192.168.0.0/16"),  // private
	netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"), // documentation
	netip.MustParsePrefix("203.0.113.0/24"),  // documentation
	netip.MustParsePrefix("224.0.0.0/4"),     // multicast
	netip.MustParsePrefix("240.0.0.0/4"),     // reserved, and the limited broadcast
	netip.MustParsePrefix("::/128"),          // unspecified
	netip.MustParsePrefix("::1/128"),         // loopback
	netip.MustParsePrefix("100::/64"),        // discard-only
	netip.MustParsePrefix("2001::/32"),       // Teredo
	netip.MustParsePrefix("2001:2::/48"),     // benchmarking
	netip.MustParsePrefix("2001:10::/28"),    // ORCHID
	netip.MustParsePrefix("2001:20::/28"),    // ORCHIDv2
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
	netip.MustParsePrefix("2002::/16"),       // 6to4
	netip.MustParsePrefix("fc00::/7"),        // unique local
	netip.MustParsePrefix("fe80::/10"),       // link-local
	netip.MustParsePrefix("fec0::/10"),       // site-local
	netip.MustParsePrefix("ff00::/8"),        // multicast
}

// The IPv6 ranges an IPv4 address is embedded in, which Is checks as that IPv4 address as well:
// NAT64's well-known prefix, its local-use range, and the deprecated IPv4-compatible addresses.
var (
	nat64WellKnown = netip.MustParsePrefix("64:ff9b::/96")
	nat64LocalUse  = netip.MustParsePrefix("64:ff9b:1::/48")
	ipv4Compatible = netip.MustParsePrefix("::/96")
)

// Is reports whether addr is a public destination: a valid address in none of Refused and none of
// own, a caller's own ranges, such as its host's or its place's. An IPv4 address mapped into IPv6 is
// read as the IPv4 address it maps, one embedded in NAT64's ranges or an IPv4-compatible address is
// checked as the IPv4 address it embeds as well, and a zone is ignored.
func Is(addr netip.Addr, own ...netip.Prefix) bool {
	addr = addr.WithZone("").Unmap()
	if !addr.IsValid() {
		return false
	}
	for _, checked := range append([]netip.Addr{addr}, embeddedIPv4(addr)...) {
		if inAny(checked, Refused) || inAny(checked, own) {
			return false
		}
	}

	return true
}

// embeddedIPv4 answers the IPv4 address addr embeds in its last 32 bits, where it is of NAT64's
// ranges or IPv4-compatible. A local-use NAT64 prefix is read as a /96 within its range, the form RFC
// 6052 gives the well-known prefix: a shorter one puts the address elsewhere, and is not read.
func embeddedIPv4(addr netip.Addr) []netip.Addr {
	if !addr.Is6() || !nat64WellKnown.Contains(addr) && !nat64LocalUse.Contains(addr) && !ipv4Compatible.Contains(addr) {
		return nil
	}
	b := addr.As16()

	return []netip.Addr{netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})}
}

// inAny reports whether one of prefixes holds addr.
func inAny(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}

	return false
}
