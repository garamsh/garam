package pcaddress_test

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/internal/pctold"
	"github.com/garamsh/garam/bot/internal/pctold/pctoldtest"
)

// told writes content to the file the environment names.
func told(t *testing.T, content string) pcaddress.Told {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pc-addresses")
	pctoldtest.Write(t, file, content)
	t.Setenv(pcaddress.Variable, file)

	return pcaddress.FromEnvironment()
}

// holding is a file's content that holds for so much longer.
func holding(t *testing.T, left time.Duration, networks string) string {
	t.Helper()

	return pctoldtest.Content(t, `"networks":`+networks, left, 0)
}

func TestTold_RefusesThePCsOwnAddressesAndTheirNetworks(t *testing.T) {
	pc := told(t, holding(t, 20*time.Second, `["93.184.216.34/24","2606:2800:220:1::5/64"]`))
	for _, own := range []string{"93.184.216.34", "::ffff:93.184.216.34", "2606:2800:220:1::5", "2606:2800:220:1::5%eth0", "64:ff9b::5db8:d822", "2002:5db8:d822::1",
		"93.184.216.35", "::ffff:93.184.216.35", "2606:2800:220:1::6", "2606:2800:220:1::6%eth0", "64:ff9b::5db8:d823", "2002:5db8:d823::1"} {
		require.ErrorContains(t, pc.Refuses(netip.MustParseAddr(own)), "blocked as an address of this PC", own)
	}
	for _, other := range []string{"93.184.217.34", "2606:2800:220:2::5", "64:ff9b::5db8:d922", "2002:5db8:d922::1", "2606:2800:5db8:d822::1"} {
		assert.NoError(t, pc.Refuses(netip.MustParseAddr(other)), other)
	}
}

func TestTold_RefusesTheAddressAloneWhereItsPrefixLengthIsNoNetworks(t *testing.T) {
	pc := told(t, holding(t, 20*time.Second, `["93.184.216.34/7","2606:2800:220:1::5/15"]`))
	for addr, own := range map[string]bool{"93.184.216.34": true, "93.184.216.35": false, "2606:2800:220:1::5": true, "2606:2800:220:1::6": false} {
		assert.Equal(t, own, pc.Refuses(netip.MustParseAddr(addr)) != nil, addr)
	}
	pc = told(t, holding(t, 20*time.Second, `["93.184.216.34/8","2606:2800:220:1::5/16"]`))
	for _, addr := range []string{"93.1.2.3", "2606::1"} {
		require.Error(t, pc.Refuses(netip.MustParseAddr(addr)), addr)
	}
}

// Every address of this machine is given, loopback among them, with the length its interface has.
func TestHere_GivesTheMachinesAddresses(t *testing.T) {
	here, err := pcaddress.Here()
	require.NoError(t, err)
	require.NotEmpty(t, here)
	for addr, own := range map[string]bool{
		"127.0.0.1": true, "127.0.0.2": true, "64:ff9b::7f00:1": true, "2002:7f00:1::1": true,
		"93.184.216.34": false, "64:ff9b::5db8:d822": false,
	} {
		assert.Equal(t, own, pcaddress.LeadsInto(here, netip.MustParseAddr(addr)), addr)
	}
}

func TestTold_RefusesEverythingWhereNothingHolds(t *testing.T) {
	addr := netip.MustParseAddr("93.184.216.34")
	require.NoError(t, told(t, holding(t, 20*time.Second, `[]`)).Refuses(addr), "a PC with no address")
	for name, content := range map[string]string{
		"it ran out":              holding(t, -time.Second, `[]`),
		"it holds too long":       holding(t, pctold.Holds+time.Minute, `[]`),
		"it names no networks":    holding(t, 20*time.Second, `null`),
		"an address is wrong":     holding(t, 20*time.Second, `["93.184.216.34"]`),
		"an address is empty":     holding(t, 20*time.Second, `["93.184.216.35/24",""]`),
		"IPv4 is written as IPv6": holding(t, 20*time.Second, `["::ffff:93.184.216.35/120"]`),
		"an address has a zone":   holding(t, 20*time.Second, `["93.184.216.35/24","fe80::1%en0/64"]`),
		"an address is null":      holding(t, 20*time.Second, `[null]`),
		"it is too large":         holding(t, 20*time.Second, `[]`) + strings.Repeat(" ", 64<<10),
		"the clock went on":       pctoldtest.Content(t, `"networks":[]`, 20*time.Second, -3*time.Second),
		"the clock went back":     pctoldtest.Content(t, `"networks":[]`, 20*time.Second, 3*time.Second),
		"it is cut":               `{"until":`,
		"it is empty":             ``,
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
	require.NoError(t, os.Unsetenv(pcaddress.Variable))
	pc, addr := pcaddress.FromEnvironment(), netip.MustParseAddr("93.184.216.34")
	assert.False(t, pc.Set())
	require.NoError(t, pc.Refuses(addr))

	require.ErrorIs(t, pc.Required().Refuses(addr), pcaddress.ErrNotTold, "another says that they are followed")
	t.Setenv(pcaddress.Variable, "")
	require.ErrorIs(t, pcaddress.FromEnvironment().Refuses(addr), pcaddress.ErrNotTold, "the variable names no file")
}
