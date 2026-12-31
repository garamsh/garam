package pcaddress

import (
	"fmt"
	"net/netip"
	"slices"
	"syscall"
	"unsafe"
)

// protocolRA is RTPROT_RA of linux/rtnetlink.h: a route a router's word made, as NetworkManager and
// systemd-networkd add it. The kernel's own reading of that word makes one of its own.
const protocolRA = 9

// routeTable asks the kernel. It is a variable for the tests.
var routeTable = syscall.NetlinkRIB

// besideRoutes are the IPv6 networks of the routes with no gateway that the kernel made for an interface or a
// router's word did, of every table. One to a single address names no network.
func besideRoutes() ([]netip.Prefix, error) {
	rib, err := routeTable(syscall.RTM_GETROUTE, syscall.AF_INET6)
	if err != nil {
		return nil, fmt.Errorf("read the routes: %w", err)
	}
	messages, err := syscall.ParseNetlinkMessage(rib)
	if err != nil {
		return nil, fmt.Errorf("read the routes: %w", err)
	}
	var networks []netip.Prefix
	for _, m := range messages {
		if m.Header.Type != syscall.RTM_NEWROUTE || len(m.Data) < syscall.SizeofRtMsg {
			continue
		}
		route := (*syscall.RtMsg)(unsafe.Pointer(&m.Data[0]))
		// A kernel without IPv6 answers with the routes of other families.
		if route.Family != syscall.AF_INET6 || route.Type != syscall.RTN_UNICAST ||
			route.Dst_len == 128 || route.Protocol != syscall.RTPROT_KERNEL && route.Protocol != protocolRA {
			continue
		}
		attributes, err := syscall.ParseNetlinkRouteAttr(&m)
		if err != nil {
			return nil, fmt.Errorf("read a route: %w", err)
		}
		// Every address there is, which has no destination of its own.
		to, direct := netip.IPv6Unspecified(), true
		for _, a := range attributes {
			switch a.Attr.Type {
			case syscall.RTA_DST:
				to, _ = netip.AddrFromSlice(a.Value)
			case syscall.RTA_GATEWAY, syscall.RTA_MULTIPATH: // Each of several ways has a gateway in IPv6.
				direct = false
			}
		}
		network := netip.PrefixFrom(to, int(route.Dst_len))
		if !network.IsValid() {
			return nil, fmt.Errorf("read a route: %d bits of %s are no network", route.Dst_len, to)
		}
		if direct {
			networks = append(networks, network)
		}
	}
	slices.SortFunc(networks, netip.Prefix.Compare)

	return slices.Compact(networks), nil
}
