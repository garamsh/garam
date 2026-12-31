package pcaddress_test

import (
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// routesChild marks the run of this test in a network of its own, and noLink is its exit where the kernel
// makes it no interface.
const (
	routesChild = "GARAM_BOT_ROUTES_CHILD"
	noLink      = 3
)

// TestHere_GivesTheNetworksThatRoutesNameBesideTheMachine reads a network of the test's own, which has an
// address of DHCPv6 and the routes of a router's word, of the kernel and of a VPN. It skips where a host lets
// no one make such a network, unless GARAM_BOT_REQUIRE_USERNS says that it must.
func TestHere_GivesTheNetworksThatRoutesNameBesideTheMachine(t *testing.T) {
	if os.Getenv(routesChild) != "" {
		readRoutes(t)
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	child.Env = append(os.Environ(), routesChild+"=1")
	child.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getgid(), Size: 1}},
	}
	out, err := child.CombinedOutput()
	var exited *exec.ExitError
	if refused := err != nil && !errors.As(err, &exited); refused || exited != nil && exited.ExitCode() == noLink {
		if os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
			t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but this host lets the test make no network: %v: %s", err, out)
		}
		t.Skipf("this host lets the test make no network: %v: %s", err, out)
	}
	require.NoError(t, err, string(out))
}

func readRoutes(t *testing.T) {
	ip := func(line string) ([]byte, error) { return exec.Command("ip", strings.Fields(line)...).CombinedOutput() }
	made := false
	for _, kind := range []string{"dummy", "bridge", "veth"} {
		out, err := ip("link add d0 type " + kind)
		if made = err == nil; made {
			break
		}
		t.Log(kind, err, string(out))
	}
	if !made {
		os.Exit(noLink)
	}
	for _, line := range []string{
		"link set d0 up",
		"addr add 2606:2800:220:1::5/128 dev d0 nodad",
		"addr add 93.184.216.34/32 dev d0",
		"-6 route add 2606:2800:220:1::/64 dev d0 proto ra",
		"-6 route add 2606:2800:220:2::/64 dev d0 proto kernel table 100",
		"-6 route add default via 2606:2800:220:1::1 dev d0 proto ra",
		"-6 route add 2606:2800:220:3::/64 via 2606:2800:220:1::1 dev d0 proto ra",
		"-6 route add 2606:2800:220:7::/64 proto ra nexthop via 2606:2800:220:1::1 dev d0 nexthop via 2606:2800:220:1::2 dev d0",
		"addr add 2606:2800:220:9::1 peer 2606:2800:220:9::2 dev d0 nodad",
		"-6 route add 2606:2800:220:4::/64 dev d0 proto static",
		"-6 route add 2606:2800:220:5::/64 dev d0 proto boot",
		"-6 route add 2000::/3 dev d0 proto kernel",
		"-6 route add ::/1 dev d0 proto kernel",
		"-6 route add blackhole 2606:2800:220:6::/64 proto kernel",
	} {
		out, err := ip(line)
		require.NoError(t, err, "%s: %s", line, out)
	}

	here, err := pcaddress.Here()
	require.NoError(t, err)
	for addr, own := range map[string]bool{
		"2606:2800:220:1::5": true, "2606:2800:220:1::6": true, "2606:2800:220:1::6%d0": true, "2606:2800:220:2::6": true,
		"93.184.216.34": true, "64:ff9b::5db8:d822": true,
		"2606:2800:220:3::6": false, "2606:2800:220:4::6": false, "2606:2800:220:5::6": false, "2606:2800:220:6::6": false,
		"2606:2800:220:7::6": false, "2606:2800:220:9::1": true, "2606:2800:220:9::2": false,
		"2606:4700::1111": false, "93.184.216.35": false, "1.1.1.1": false,
	} {
		assert.Equal(t, own, pcaddress.LeadsInto(here, netip.MustParseAddr(addr)), "%s of %s", addr, here)
	}
	seen := map[netip.Prefix]bool{}
	for _, network := range here {
		assert.False(t, seen[network], "%s twice", network)
		seen[network] = true
	}
}

func TestHere_FailsWhereTheRoutesCannotBeRead(t *testing.T) {
	unread := errors.New("the kernel does not say")
	t.Cleanup(pcaddress.FailRoutes(unread))
	_, err := pcaddress.Here()
	require.ErrorIs(t, err, unread)
}
