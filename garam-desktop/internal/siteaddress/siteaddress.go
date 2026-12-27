// Package siteaddress keeps, for each name a bot's secrets, services
// and model keys go to, the addresses inside a network that the owner
// confirmed (ADR-0449, ADR-0454). Such a name goes to a public address,
// or to one the owner confirmed, and to no other: an address the name
// begins to answer waits until the owner confirms it.
package siteaddress

import (
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/garamsh/garam/bot/api/publicaddr"
	"github.com/garamsh/garam/lib/errorx"
)

// Name is one name and what is known of its addresses inside a network.
// A name that answers public addresses alone has none.
type Name struct {
	Host string
	// Confirmed are the addresses the owner confirmed.
	Confirmed []netip.Addr
	// Found are the addresses the name answers now, where one of them
	// waits to be confirmed.
	Found []netip.Addr
	// Barred are the addresses the name answers now, where it answers
	// none but those that no one can confirm.
	Barred []netip.Addr
	// Taken says that Confirmed was taken at the first start, and the
	// owner has yet to be told.
	Taken bool
}

// waits says whether the owner has something to be told of n.
func (n Name) waits() bool { return len(n.Found) > 0 || len(n.Barred) > 0 || n.Taken }

// empty says whether nothing is known of n.
func (n Name) empty() bool { return len(n.Confirmed) == 0 && !n.waits() }

func (n Name) equal(o Name) bool {
	return n.Host == o.Host && n.Taken == o.Taken && slices.Equal(n.Confirmed, o.Confirmed) &&
		slices.Equal(n.Found, o.Found) && slices.Equal(n.Barred, o.Barred)
}

var (
	// ErrWaiting is a name that answers no address but those that wait
	// for the owner.
	ErrWaiting = errorx.NewWithCode(errorx.KindPermissionDenied, "siteaddress.waiting",
		"the name's address is not one the owner confirmed; the owner is asked to confirm it", nil)
	// ErrFull is ErrWaiting of a name the owner is not asked of, as too
	// many under its site wait already.
	ErrFull = errorx.NewWithCode(errorx.KindResourceExhausted, "siteaddress.full",
		"the name's address is not one the owner confirmed, and too many names of the site wait for the owner already", nil)
	// ErrBarred is a name that answers no address but those no one can
	// confirm.
	ErrBarred = errorx.NewWithCode(errorx.KindPermissionDenied, "siteaddress.barred",
		"the name's address is this computer's own, a cloud's own service or no server's", nil)
	// ErrAddress is an address that cannot be confirmed.
	ErrAddress = errorx.NewWithCode(errorx.KindInvalidArgument, "siteaddress.address",
		"only an address inside a network can be confirmed", nil)
	// ErrUnresolved is a name that answered no address.
	ErrUnresolved = errorx.NewWithCode(errorx.KindUnavailable, "siteaddress.unresolved",
		"the name's address could not be looked up", nil)
)

// inside are the ranges of networks that are no part of the internet.
var inside = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("fc00::/7"),
}

// metadata are the clouds' own services at addresses of inside. The
// others are in no range of it, and are not public.
var metadata = []netip.Prefix{
	netip.MustParsePrefix("100.100.100.200/32"),
	netip.MustParsePrefix("fd00:ec2::/32"),
	netip.MustParsePrefix("fd20:ce::254/128"),
	netip.MustParsePrefix("fd00:c1::a9fe:a9fe/128"),
	netip.MustParsePrefix("fd00:42::42/128"),
	netip.MustParsePrefix("fd00:a9fe:a9fe::1/128"),
}

// standIns is the range a VPN or a proxy on a PC answers names from in
// place of their addresses, which the egress gateway admits too.
var standIns = netip.MustParsePrefix("198.18.0.0/15")

// nat64 is NAT64's well-known prefix, whose addresses carry an IPv4
// address in their last 32 bits.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// plain is a without its zone, and the IPv4 address where a carries one.
func plain(a netip.Addr) netip.Addr {
	a = a.WithZone("").Unmap()
	if nat64.Contains(a) {
		b := a.As16()
		return netip.AddrFrom4([4]byte(b[12:]))
	}
	return a
}

// class is what may be done with an address.
type class int

const (
	// open is an address every name may go to: a public one, or one a VPN
	// answers in place of it.
	open class = iota
	// closed is an address inside a network, which the owner confirms.
	closed
	// barred is an address no one can confirm.
	barred
)

// network is where this computer stands: its own addresses, each with
// the network it is in.
type network []netip.Prefix

// classOf is the class of a, which is plain.
func (n network) classOf(a netip.Addr) class {
	holds := func(p netip.Prefix) bool { return p.Contains(a) }
	if slices.ContainsFunc(n, func(p netip.Prefix) bool { return plain(p.Addr()) == a }) || slices.ContainsFunc(metadata, holds) {
		return barred
	}
	if standIns.Contains(a) {
		return open
	}
	if slices.ContainsFunc(inside, holds) {
		return closed
	}
	if !publicaddr.Is(a) {
		return barred
	}
	// One with a public address on this computer's own network.
	if slices.ContainsFunc(n, func(p netip.Prefix) bool { return wide(p) && p.Masked().Contains(a) }) {
		return closed
	}
	return open
}

// wide says that p is a network and no mistake such as 0.0.0.0/0, as the
// egress gateway reads one.
func wide(p netip.Prefix) bool {
	if p.Addr().Is6() {
		return p.Bits() >= 16
	}
	return p.Bits() >= 8
}

// ownNetwork reads where this computer stands now.
func ownNetwork() (network, error) {
	all, err := net.InterfaceAddrs()
	if err != nil {
		return nil, errorx.Wrap(err, "read this computer's addresses")
	}
	var n network
	for _, a := range all {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			n = append(n, p)
		}
	}
	return n, nil
}

// Host is the host of site, a host with an optional port, lowercased,
// and whether site is every name under it.
func Host(site string) (host string, under bool) {
	host = strings.ToLower(strings.TrimSpace(site))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.CutPrefix(host, "*.")
}
