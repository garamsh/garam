package daemon

import (
	"net/netip"
	"testing"
)

// TestPlaceAllows_RefusesWhatIsNoPublicServers holds the daemon's resolution of a Bot's egress hosts
// to publicaddr's rule, IPv4 alone, and to none of the host's own addresses.
func TestPlaceAllows_RefusesWhatIsNoPublicServers(t *testing.T) {
	host := []netip.Addr{netip.MustParseAddr("93.184.216.7")}
	for _, addr := range []string{
		"10.0.0.1", "127.0.0.1", "169.254.169.254", "100.64.0.1", "224.0.0.1",
		"192.0.0.8", "192.0.2.1", "198.18.0.1", "198.51.100.7", "203.0.113.5", "240.0.0.1",
		"93.184.216.7",                            // the host's own
		"2606:4700::1111", "::ffff:93.184.216.34", // IPv6, which the place's rule has none of
	} {
		if placeAllows(netip.MustParseAddr(addr), host) {
			t.Errorf("placeAllows(%s) = true, want false", addr)
		}
	}
	// The control: a public IPv4 address that is not the host's passes.
	if !placeAllows(netip.MustParseAddr("93.184.216.34"), host) {
		t.Error("placeAllows(93.184.216.34) = false, want true")
	}
}
