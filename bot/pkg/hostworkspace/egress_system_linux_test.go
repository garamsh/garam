package hostworkspace

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

// systemGatewayVariable names the folder of the gateway of a booted system,
// whose service the boot test stopped (packaging/linux-system/test).
const systemGatewayVariable = "GARAM_BOT_STOPPED_GATEWAY"

// TestEgressProxy_GoesNoOtherWayWhileTheSystemsGatewayIsStopped holds, in
// garam's Linux, that a destination the gateway serves for a Bot is not
// dialed past a gateway that is not running.
func TestEgressProxy_GoesNoOtherWayWhileTheSystemsGatewayIsStopped(t *testing.T) {
	dir := os.Getenv(systemGatewayVariable)
	if dir == "" {
		t.Skip("set in garam's Linux alone")
	}
	const bot, served, other = "boot-test", "served.example.com", "other.example.com"
	require.NoError(t, egresssocket.WriteHosts(dir, bot, []string{served}))
	t.Cleanup(func() { assert.NoError(t, egresssocket.RemoveHosts(dir, bot)) })
	rules := newEgressRules(nil, true)
	rules.gateway = &gatewayRoute{dir: dir, bot: bot}
	var dialed []netip.AddrPort
	e := &egressProxy{rules: rules, log: slog.New(slog.DiscardHandler), net: hostnet.Net{
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return []netip.Addr{publicAddr}, nil },
		DialAddr: func(_ context.Context, to netip.AddrPort) (net.Conn, error) {
			dialed = append(dialed, to)
			near, far := net.Pipe()
			t.Cleanup(func() { _ = far.Close() })
			return near, nil
		},
	}}

	_, err := e.dial(t.Context(), "tcp", served+":443")
	require.Error(t, err)
	assert.Empty(t, dialed, "dialed past the gateway")

	// Without this the above would hold of a proxy that reaches nothing.
	conn, err := e.dial(t.Context(), "tcp", other+":443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Len(t, dialed, 1)
}
