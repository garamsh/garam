package pcaddress_test

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/internal/pcaddress"
)

// told writes content to the file the environment names.
func told(t *testing.T, content string) pcaddress.Told {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pc-addresses")
	require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	t.Setenv(pcaddress.Variable, file)

	return pcaddress.FromEnvironment()
}

// holding is a file's content that holds for so much longer.
func holding(t *testing.T, left time.Duration, networks string) string {
	t.Helper()
	var now unix.Timespec
	require.NoError(t, unix.ClockGettime(unix.CLOCK_BOOTTIME, &now))

	return fmt.Sprintf(`{"until":%f,"networks":%s}`, (time.Duration(now.Nano()) + left).Seconds(), networks)
}

func TestTold_RefusesThePCsOwnAddressAlone(t *testing.T) {
	pc := told(t, holding(t, 20*time.Second, `["93.184.216.34/24","2606:2800:220:1::5/64"]`))
	for _, own := range []string{"93.184.216.34", "::ffff:93.184.216.34", "2606:2800:220:1::5"} {
		require.ErrorContains(t, pc.Refuses(netip.MustParseAddr(own)), "the PC's own", own)
	}
	for _, other := range []string{"93.184.216.35", "2606:2800:220:1::6"} {
		assert.NoError(t, pc.Refuses(netip.MustParseAddr(other)), other)
	}
}

func TestTold_RefusesEverythingWhereNothingHolds(t *testing.T) {
	addr := netip.MustParseAddr("93.184.216.34")
	require.NoError(t, told(t, holding(t, 20*time.Second, `[]`)).Refuses(addr), "a PC with no address")
	for name, content := range map[string]string{
		"it ran out":           holding(t, -time.Second, `[]`),
		"it holds too long":    holding(t, pcaddress.Holds+time.Minute, `[]`),
		"it names no networks": holding(t, 20*time.Second, `null`),
		"an address is wrong":  holding(t, 20*time.Second, `["93.184.216.34"]`),
		"it is cut":            `{"until":`,
		"it is empty":          ``,
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, told(t, content).Refuses(addr), pcaddress.ErrNotTold)
		})
	}
	t.Setenv(pcaddress.Variable, filepath.Join(t.TempDir(), "none"))
	require.ErrorIs(t, pcaddress.FromEnvironment().Refuses(addr), pcaddress.ErrNotTold)
}

func TestTold_RefusesNothingOnAPCThatRunsItsBotsItself(t *testing.T) {
	t.Setenv(pcaddress.Variable, "")
	pc := pcaddress.FromEnvironment()
	assert.False(t, pc.Set())
	assert.NoError(t, pc.Refuses(netip.MustParseAddr("93.184.216.34")))
}
