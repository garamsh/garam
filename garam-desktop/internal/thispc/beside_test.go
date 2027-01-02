package thispc

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOnLink_IsTheNetworksBesideAnInterfaceAndNoOther(t *testing.T) {
	none, router := netip.MustParseAddr("::"), netip.MustParseAddr("fe80::1")
	to := netip.MustParsePrefix

	got := onLink([]way{
		{to: to("2001:db8:1::5/64"), gateway: none},
		{to: to("fe80::/64"), gateway: none},
		{to: to("::/0"), gateway: none},
		{to: to("2001:db8:2::/64"), gateway: router},
		{to: to("2001:db8:1::5/128"), gateway: none},
		{to: to("ff00::/8"), gateway: none},
		{to: to("2000::/3"), gateway: none, added: true},
	})

	assert.Equal(t, []netip.Prefix{to("2001:db8:1::/64"), to("fe80::/64")}, got)
}
