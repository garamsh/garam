package daemon_test

import (
	"errors"
	"fmt"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

// In garam's Linux on a PC, a declared host is resolved only while the PC's addresses are told, and never to
// one of them or of their networks.
func TestService_AllowsNoAddressOfThePCAroundItsLinux(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pc-addresses")
	t.Setenv(pcaddress.Variable, file)
	f, svc := startWithWorkspaceAnd(t, true, resolveTestHost)
	reason := func() string {
		t.Helper()
		_, _, err := svc.PutObject("Bot", "ada", egressBot("ada", "example.com"), daemon.Precondition{})
		require.NoError(t, err)
		_, reason, _, ok := egressCondition(t, svc, "ada")
		require.True(t, ok)
		return reason
	}
	tell := func(address string) {
		t.Helper()
		pctoldtest.Tell(t, file, fmt.Sprintf(`"networks":["%s/24"]`, address), 20*time.Second)
	}
	assert.Equal(t, "ResolutionFailed", reason(), "nothing is told yet")

	addresses, err := resolveTestHost("example.com")
	require.NoError(t, err)
	tell(addresses[0].String())
	f.clock.Add(10 * time.Minute)
	assert.Equal(t, "NoAllowedHosts", reason(), "it is the PC's own")

	tell(addresses[0].Next().String())
	assert.Equal(t, "NoAllowedHosts", reason(), "it is in the PC's network")

	tell("198.51.100.7")
	assert.Equal(t, "HostsEnforced", reason(), "the PC has another, so the host is resolved again")
}

// On a PC that runs its bots itself, a declared host is resolved to no address of that PC's networks, and again
// once the PC has others.
func TestService_AllowsNoAddressOfItsOwnPCsNetworks(t *testing.T) {
	var networks []netip.Prefix
	var unread error
	f := newFixture(t)
	f.opts.HostAddresses = func() ([]netip.Prefix, error) { return networks, unread }
	svc := startFixtureWithWorkspace(t, f, true, resolveTestHost)
	addresses, err := resolveTestHost("example.com")
	require.NoError(t, err)
	for _, c := range []struct{ network, reason string }{
		{addresses[0].Next().String() + "/24", "NoAllowedHosts"},
		{addresses[0].String() + "/32", "NoAllowedHosts"},
		{addresses[0].Next().String() + "/1", "HostsEnforced"},
	} {
		networks = []netip.Prefix{netip.MustParsePrefix(c.network)}
		_, _, err := svc.PutObject("Bot", "ada", egressBot("ada", "example.com"), daemon.Precondition{})
		require.NoError(t, err)
		_, reason, message, ok := egressCondition(t, svc, "ada")
		require.True(t, ok)
		assert.Equal(t, c.reason, reason, c.network)
		assert.Equal(t, c.reason == "NoAllowedHosts", strings.Contains(message, "example.com (an address of this PC or of a network it is on)"), message)
	}
	unread = errors.New("the kernel does not say")
	_, _, err = svc.PutObject("Bot", "bo", egressBot("bo", "example.com"), daemon.Precondition{})
	require.NoError(t, err)
	_, reason, _, ok := egressCondition(t, svc, "bo")
	require.True(t, ok)
	assert.Equal(t, "ResolutionFailed", reason)
}
