// Package publicaddr decides whether an address is a public destination: the one rule by which a
// workspace's egress (interface 3's NET-1) and a tool proxy's dial (interface 8's SEC-4) refuse an
// address no public server is at. It is no interface of its own, and states no requirement: each
// interface's specification states what it refuses, and this package is what their implementations
// in this repository decide it with.
package publicaddr

import "net/netip"

// Refused are the ranges no public server is at. Of IPv4: what is not global unicast (unspecified,
// loopback, link-local, multicast and broadcast), what is private, the ranges of IANA's special-purpose
// registry that are no public server's, and a cloud's own host service. Of IPv6: all but 2000::/3, the
// one range global unicast addresses are given from, and in it the special-purpose ranges and the 6to4
// and Teredo relays, whose IPv4 end a caller cannot check. A packet filter that cannot read an IPv4
// address embedded in IPv6 takes this list as it stands, and so refuses NAT64 whole.
var Refused = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),        // this network
	netip.MustParsePrefix("10.0.0.0/8"),       // private
	netip.MustParsePrefix("100.64.0.0/10"),    // shared address space
	netip.MustParsePrefix("127.0.0.0/8"),      // loopback
	netip.MustParsePrefix("168.63.129.16/32"), // Azure's host service, which only a machine of Azure's reaches
	netip.MustParsePrefix("169.254.0.0/16"),   // link-local, the cloud metadata services among them
	netip.MustParsePrefix("172.16.0.0/12"),    // private
	netip.MustParsePrefix("192.0.0.0/24"),     // IETF protocol assignments
	netip.MustParsePrefix("192.0.2.0/24"),     // documentation
	netip.MustParsePrefix("192.88.99.0/24"),   // the deprecated 6to4 relay anycast
	netip.MustParsePrefix("192.168.0.0/16"),   // private
	netip.MustParsePrefix("198.18.0.0/15"),    // benchmarking
	netip.MustParsePrefix("198.51.100.0/24"),  // documentation
	netip.MustParsePrefix("203.0.113.0/24"),   // documentation
	netip.MustParsePrefix("224.0.0.0/4"),      // multicast
	netip.MustParsePrefix("240.0.0.0/4"),      // reserved, and the limited broadcast
	netip.MustParsePrefix("::/3"),             // below 2000::/3: unspecified, loopback, discard-only and NAT64's local use among them
	netip.MustParsePrefix("2001::/23"),        // IETF protocol assignments, Teredo, benchmarking and ORCHID among them
	netip.MustParsePrefix("2001:db8::/32"),    // documentation
	netip.MustParsePrefix("2002::/16"),        // 6to4
	netip.MustParsePrefix("3fff::/20"),        // documentation
	netip.MustParsePrefix("4000::/2"),         // above 2000::/3, segment routing among them
	netip.MustParsePrefix("8000::/1"),         // above 2000::/3: unique local, link-local, site-local and multicast among them
}

// nat64 is NAT64's well-known prefix, whose addresses Is checks as the IPv4 address in their last 32
// bits. The local-use prefix 64:ff9b:1::/48 is not read so: RFC 8215 leaves where the IPv4 address
// stands in it to each network, so what an address of it reaches cannot be known.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// Is reports whether addr is a public destination: a valid address in none of Refused and none of
// own, a caller's own ranges, such as its host's or its place's. An IPv4 address mapped into IPv6 or
// carried under NAT64's well-known prefix is read as that IPv4 address, the latter checked against own
// as it stands too, and a zone is ignored.
func Is(addr netip.Addr, own ...netip.Prefix) bool {
	addr = addr.WithZone("").Unmap()
	if !addr.IsValid() || inAny(addr, own) {
		return false
	}
	if nat64.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}

	return !inAny(addr, Refused) && !inAny(addr, own)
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
