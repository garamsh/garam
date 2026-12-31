package thispc

import (
	"errors"
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func reads(t *testing.T, addrs func() ([]net.Addr, error), beside func() ([]netip.Prefix, error)) {
	t.Helper()
	a, r := interfaceAddrs, routes
	t.Cleanup(func() { interfaceAddrs, routes = a, r })
	interfaceAddrs, routes = addrs, beside
}

func TestAddresses_HasEachNetworkOnce(t *testing.T) {
	reads(t, func() ([]net.Addr, error) {
		var addrs []net.Addr
		for _, a := range []string{"192.0.2.4/24", "127.0.0.1/8", "2001:db8:1::5/128", "2001:db8:2::5/64", "2001:db8:2::5/64"} {
			ip, network, err := net.ParseCIDR(a)
			require.NoError(t, err)
			addrs = append(addrs, &net.IPNet{IP: ip, Mask: network.Mask})
		}
		return addrs, nil
	}, func() ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("2001:db8:2::/64"), netip.MustParsePrefix("2001:db8:1::/64"), netip.MustParsePrefix("2001:db8:1::/64")}, nil
	})
	networks, err := Addresses(t.Context())
	require.NoError(t, err)
	want := []string{"127.0.0.1/8", "192.0.2.4/24", "2001:db8:1::/64", "2001:db8:1::5/128", "2001:db8:2::5/64"}
	var got []string
	for _, n := range networks {
		got = append(got, n.String())
	}
	assert.Equal(t, want, got)
}

// A list that lacked a network would have a bot reach it.
func TestAddresses_FailsWhereAnyCannotBeRead(t *testing.T) {
	unread := errors.New("the system does not say")
	none := func() ([]netip.Prefix, error) { return nil, nil }
	reads(t, func() ([]net.Addr, error) { return nil, unread }, none)
	_, err := Addresses(t.Context())
	require.ErrorIs(t, err, unread)
	reads(t, func() ([]net.Addr, error) { return nil, nil }, func() ([]netip.Prefix, error) { return nil, unread })
	_, err = Addresses(t.Context())
	require.ErrorIs(t, err, unread)
	reads(t, func() ([]net.Addr, error) { return []net.Addr{&net.UnixAddr{Name: "no address"}}, nil }, none)
	_, err = Addresses(t.Context())
	require.Error(t, err)
}
