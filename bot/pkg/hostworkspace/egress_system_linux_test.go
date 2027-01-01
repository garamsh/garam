package hostworkspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

// systemGatewayVariable names the folder of the gateway of a booted system
// (packaging/linux-system/test).
const systemGatewayVariable = "GARAM_BOT_STOPPED_GATEWAY"

// TestEgressProxy_GoesNoOtherWayWhileTheSystemsGatewayIsStopped holds, in
// garam's Linux, that a destination the gateway serves for a Bot is not
// dialed past the gateway once that gateway, which carried the Bot's
// connections, is killed and stopped.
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
	// The Bot's table holds another host than the one asked for, so the
	// gateway's answer is its own refusal, which needs no network.
	table, err := json.Marshal(map[string]any{"forbidden": []string{}, "workspaces": []map[string]any{{
		"id": egresssocket.ID(bot), "socket": egresssocket.Proxy(dir, bot), "hosts": []string{other},
	}}})
	require.NoError(t, err)
	answers := func() {
		t.Helper()
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			assert.NoError(c, putTable(t.Context(), egresssocket.Control(dir), table))
			_, err := e.dial(t.Context(), "tcp", served+":443")
			assert.ErrorIs(c, err, errRefused)
			assert.ErrorContains(c, err, "by the egress gateway")
		}, time.Minute, time.Second)
		require.Empty(t, dialed, "dialed past the gateway")
	}
	answers()
	// One that was killed leaves its sockets, and the one that follows takes
	// the table all the same.
	systemctl(t, "kill", "--kill-whom=main", "--signal=KILL")
	answers()

	systemctl(t, "kill", "--kill-whom=main", "--signal=KILL")
	systemctl(t, "stop")
	_, err = e.dial(t.Context(), "tcp", served+":443")
	require.Error(t, err)
	require.NotErrorIs(t, err, errRefused, "the gateway still answers")
	assert.Empty(t, dialed, "dialed past the gateway")

	// Without this the above would hold of a proxy that reaches nothing.
	conn, err := e.dial(t.Context(), "tcp", other+":443")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	assert.Len(t, dialed, 1)
}

func systemctl(t *testing.T, args ...string) {
	t.Helper()
	args = append(append([]string{"--user"}, args...), "garam-egress.service")
	out, err := exec.CommandContext(t.Context(), "systemctl", args...).CombinedOutput()
	require.NoError(t, err, string(out))
}

// putTable sets the gateway's table at its control socket.
func putTable(ctx context.Context, control string, table []byte) error {
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", control)
		}}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://sluice/v1/table", bytes.NewReader(table))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		said, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("the gateway answered %s: %s", resp.Status, said)
	}
	return nil
}
