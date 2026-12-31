package thispc

import (
	"errors"
	"fmt"
	"math/bits"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

// notBeside is a route that names no network beside an interface: one over
// a gateway, to a single address, or to a group, and one that a program or
// a person added, as a VPN does for what it carries. macOS makes the
// routes of its addresses' networks and of a router's word without any of
// these.
const notBeside = syscall.RTF_GATEWAY | syscall.RTF_HOST | syscall.RTF_MULTICAST | syscall.RTF_STATIC

func besideRoutes() ([]netip.Prefix, error) {
	rib, err := route.FetchRIB(syscall.AF_INET6, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, err
	}
	messages, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return nil, err
	}
	return beside(messages)
}

func beside(messages []route.Message) ([]netip.Prefix, error) {
	var networks []netip.Prefix
	for _, m := range messages {
		r, ok := m.(*route.RouteMessage)
		if !ok || r.Flags&syscall.RTF_UP == 0 || r.Flags&notBeside != 0 {
			continue
		}
		if len(r.Addrs) <= syscall.RTAX_NETMASK {
			return nil, errors.New("a route names no network")
		}
		to, ok := r.Addrs[syscall.RTAX_DST].(*route.Inet6Addr)
		mask, masked := r.Addrs[syscall.RTAX_NETMASK].(*route.Inet6Addr)
		if !ok || !masked {
			return nil, fmt.Errorf("a route of IPv6 names %T with %T", r.Addrs[syscall.RTAX_DST], r.Addrs[syscall.RTAX_NETMASK])
		}
		length := 0
		for _, b := range mask.IP {
			length += bits.OnesCount8(b)
		}
		networks = append(networks, netip.PrefixFrom(netip.AddrFrom16(to.IP), length).Masked())
	}
	return networks, nil
}
