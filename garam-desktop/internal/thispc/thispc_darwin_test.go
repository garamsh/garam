package thispc

import (
	"net/netip"
	"os/exec"
	"regexp"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

func routeTo(t *testing.T, to string, flags int) *route.RouteMessage {
	t.Helper()
	p := netip.MustParsePrefix(to)
	var mask [16]byte
	for i := range p.Bits() {
		mask[i/8] |= 0x80 >> (i % 8)
	}
	return &route.RouteMessage{Flags: flags, Addrs: []route.Addr{
		&route.Inet6Addr{IP: p.Addr().As16()}, &route.LinkAddr{}, &route.Inet6Addr{IP: mask},
	}}
}

// The flags are those that macOS 26 answered for each.
func TestBeside_TakesTheNetworksThatMacOSMade(t *testing.T) {
	const up, cloning, prcloning = syscall.RTF_UP, syscall.RTF_CLONING, syscall.RTF_PRCLONING
	networks, err := beside([]route.Message{
		routeTo(t, "2001:db8:1::/64", up|cloning),                                     // an address's, and a router's word
		routeTo(t, "fe80::/64", up|cloning|syscall.RTF_IFSCOPE),                       // of one interface alone
		routeTo(t, "2001:db8:2::/64", up|syscall.RTF_STATIC|prcloning),                // a VPN's or a person's
		routeTo(t, "2001:db8:3::/64", up|syscall.RTF_GATEWAY|syscall.RTF_STATIC),      // over a gateway
		routeTo(t, "::/0", up|syscall.RTF_GATEWAY|prcloning),                          // the way out
		routeTo(t, "2001:db8:1::1/128", up|syscall.RTF_HOST|syscall.RTF_WASCLONED),    // one device
		routeTo(t, "ff02::/32", up|cloning|syscall.RTF_MULTICAST|syscall.RTF_IFSCOPE), // a group
		routeTo(t, "2001:db8:4::/64", cloning),                                        // of an interface that is down
	})
	require.NoError(t, err)
	assert.Equal(t, []netip.Prefix{netip.MustParsePrefix("2001:db8:1::/64"), netip.MustParsePrefix("fe80::/64")}, networks)

	unread := routeTo(t, "2001:db8:1::/64", up|cloning)
	unread.Addrs[syscall.RTAX_NETMASK] = nil
	_, err = beside([]route.Message{unread})
	require.Error(t, err)
	unread.Addrs = unread.Addrs[:1]
	_, err = beside([]route.Message{unread})
	require.Error(t, err)
}

// Each interface's own network has a route of macOS's making.
func TestBesideRoutes_ReadsThisMacs(t *testing.T) {
	networks, err := besideRoutes()
	require.NoError(t, err)
	assert.Contains(t, networks, netip.MustParsePrefix("fe80::/64"), "the loopback's")
	for _, n := range networks {
		assert.Less(t, n.Bits(), 128)
		assert.NotZero(t, n.Bits())
	}
	addresses, err := Addresses(t.Context())
	require.NoError(t, err)
	assert.Contains(t, addresses, netip.MustParsePrefix("127.0.0.1/8"))
}

func TestMemory_IsWhatVMStatCounts(t *testing.T) {
	m, err := Memory(t.Context())
	require.NoError(t, err)
	total, err := unix.SysctlUint64("hw.memsize")
	require.NoError(t, err)
	assert.Equal(t, total, m.Total)

	out, err := exec.CommandContext(t.Context(), "/usr/bin/vm_stat").Output()
	require.NoError(t, err)
	var pages uint64
	for _, name := range []string{"Pages free", "File-backed pages", "Pages purgeable"} {
		found := regexp.MustCompile(name + `:\s+(\d+)\.`).FindSubmatch(out)
		require.NotNil(t, found, name)
		n, err := strconv.ParseUint(string(found[1]), 10, 64)
		require.NoError(t, err)
		pages += n
	}
	want := pages * uint64(unix.Getpagesize())
	if m.Available == 0 {
		pressure, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
		require.NoError(t, err)
		require.Greater(t, pressure, uint32(normal), "or it is short of memory")
		return
	}
	assert.InDelta(t, want, m.Available, float64(total)/10, "the two were read one after the other")
	t.Logf("total %d MiB, available %d MiB, by vm_stat %d MiB", m.Total>>20, m.Available>>20, want>>20)
}

func TestMemoryOf_HasNoneWhileMacOSIsShortOfIt(t *testing.T) {
	assert.Equal(t, bridge.Memory{Total: 8, Available: 3}, memoryOf(8, 3, normal))
	assert.Equal(t, bridge.Memory{Total: 8, Available: 8}, memoryOf(8, 9, normal), "counts of moments that differ")
	for _, pressure := range []uint32{2, 4} {
		assert.Equal(t, bridge.Memory{Total: 8}, memoryOf(8, 3, pressure))
	}
}
