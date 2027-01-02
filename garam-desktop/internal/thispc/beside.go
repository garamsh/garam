package thispc

import "net/netip"

// Who added a route, as NL_ROUTE_PROTOCOL and NL_ROUTE_ORIGIN say it.
const (
	protocolSet  = 3 // MIB_IPPROTO_NETMGMT
	originManual = 0 // NlroManual
)

// byHand says whether a person or a program added a route.
func byHand(protocol, origin uint32) bool {
	return protocol == protocolSet && origin == originManual
}

// way is what is read of a route of IPv6 on Windows.
type way struct {
	to      netip.Prefix
	gateway netip.Addr
	// added is a route that a person or a program added, as a VPN does for
	// what it carries.
	added bool
}

// onLink are the networks that ways have beside an interface: one over no
// gateway, to more than a single address and less than all, to no group,
// and not added by hand.
func onLink(ways []way) []netip.Prefix {
	var networks []netip.Prefix
	for _, w := range ways {
		if w.added || !w.gateway.IsUnspecified() || w.to.Bits() == 0 || w.to.IsSingleIP() || w.to.Addr().IsMulticast() {
			continue
		}
		networks = append(networks, w.to.Masked())
	}
	return networks
}
