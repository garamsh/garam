// Package thispc reads what garam's Linux is told of the PC it runs on
// (ADR-0477 decisions 24 and 32): its addresses, each with its network,
// and its memory. A Linux PC runs its bots itself and tells nobody.
package thispc

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
)

// They are variables for the tests.
var (
	interfaceAddrs = net.InterfaceAddrs
	routes         = besideRoutes
)

// Addresses are the PC's by the rule that a Linux PC reads its own by (bot
// ADR 0147, bot/internal/pcaddress): those of every interface, each with
// the prefix length of its network, and each IPv6 network that a route of
// the system's or of a router's word has beside an interface. It is an
// error where one of them cannot be read.
func Addresses(context.Context) ([]netip.Prefix, error) {
	addrs, err := interfaceAddrs()
	if err != nil {
		return nil, fmt.Errorf("list the PC's addresses: %w", err)
	}
	networks := make([]netip.Prefix, 0, len(addrs))
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err != nil {
			return nil, fmt.Errorf("read the PC's addresses: %w", err)
		}
		networks = append(networks, p)
	}
	beside, err := routes()
	if err != nil {
		return nil, fmt.Errorf("list the networks beside the PC: %w", err)
	}
	for _, network := range beside {
		if !slices.ContainsFunc(networks, func(p netip.Prefix) bool { return p.Masked() == network }) {
			networks = append(networks, network)
		}
	}
	slices.SortFunc(networks, func(a, b netip.Prefix) int { return cmp.Or(a.Addr().Compare(b.Addr()), a.Bits()-b.Bits()) })
	return slices.Compact(networks), nil
}
