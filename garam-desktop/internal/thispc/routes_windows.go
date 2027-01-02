package thispc

import (
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MIB_IPPROTO_NETMGMT and NlroManual, of a route that was set and not
// learned.
const (
	protocolSet  = 3
	originManual = 0
)

func besideRoutes() ([]netip.Prefix, error) {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_INET6, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	rows := table.Rows()
	ways := make([]way, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		to := (*windows.RawSockaddrInet6)(unsafe.Pointer(&r.DestinationPrefix.Prefix))
		next := (*windows.RawSockaddrInet6)(unsafe.Pointer(&r.NextHop))
		ways = append(ways, way{
			to:      netip.PrefixFrom(netip.AddrFrom16(to.Addr), int(r.DestinationPrefix.PrefixLength)),
			gateway: netip.AddrFrom16(next.Addr),
			added:   r.Protocol == protocolSet && r.Origin == originManual,
		})
	}
	return onLink(ways), nil
}
