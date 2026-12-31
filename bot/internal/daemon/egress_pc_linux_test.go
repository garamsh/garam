package daemon_test

import (
	"fmt"
	"path/filepath"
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
