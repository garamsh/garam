// Package hostnet is how the host's egress proxy reaches the outside, which only code of this module
// may replace: the packages that take a Net name its type in a field no outside module can fill.
package hostnet

import (
	"context"
	"net"
	"net/netip"

	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// Net is how the proxy reaches the outside: the name lookup, the connection it makes and the machine's own addresses, which are
// the system's where a field is nil. A test of the browser sandbox gives it a name that resolves to a
// public address and a connection to a server of its own, so that the rules above them are what is
// under test.
type Net struct {
	// LookupIP resolves a name.
	LookupIP func(ctx context.Context, host string) ([]netip.Addr, error)
	// DialAddr connects to an address the rules passed.
	DialAddr func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
	// Here gives the addresses of the machine, each with its network's prefix length.
	Here func() ([]netip.Prefix, error)
}

// Addresses are the machine's, by Here where it is set.
func (n Net) Addresses() ([]netip.Prefix, error) {
	if n.Here != nil {
		return n.Here()
	}

	return pcaddress.Here()
}

// Lookup resolves host, by LookupIP where it is set.
func (n Net) Lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if n.LookupIP != nil {
		return n.LookupIP(ctx, host)
	}

	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// Dial connects to addr, by DialAddr where it is set.
func (n Net) Dial(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	if n.DialAddr != nil {
		return n.DialAddr(ctx, addr)
	}
	var d net.Dialer

	return d.DialContext(ctx, "tcp", addr.String())
}
