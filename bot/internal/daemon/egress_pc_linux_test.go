package daemon_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// In garam's Linux on a PC, a declared host is resolved only while the PC's addresses are told, and never to
// one of them.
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
		var now unix.Timespec
		require.NoError(t, unix.ClockGettime(unix.CLOCK_BOOTTIME, &now))
		content := fmt.Sprintf(`{"until":%d,"networks":["%s/24"]}`, int64(time.Duration(now.Nano()).Seconds())+20, address)
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}
	assert.Equal(t, "ResolutionFailed", reason(), "nothing is told yet")

	addresses, err := resolveTestHost("example.com")
	require.NoError(t, err)
	tell(addresses[0].String())
	f.clock.Add(10 * time.Minute)
	assert.Equal(t, "NoAllowedHosts", reason(), "it is the PC's own")

	tell("198.51.100.7")
	_, svc = startWithWorkspaceAnd(t, true, resolveTestHost)
	assert.Equal(t, "HostsEnforced", reason(), "the PC has another")
}
