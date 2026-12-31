//go:build unix

package egress_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

// inLinux joins the app's folder to a Linux whose gateway is in linux, and
// answers what cuts the bridge.
func inLinux(t *testing.T, linux string) (f bridge.Folder, cut func()) {
	t.Helper()
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(linux), 0o700))
	t.Cleanup(egress.LinuxAt(egresssocket.Sockets(linux)))
	f = bridge.Folder(gatewayDir(t))
	quiet := slog.New(slog.DiscardHandler)
	pc, there := net.Pipe()
	joined := make(chan *bridge.Bridge, 1)
	go func() {
		b, err := bridge.Join(context.Background(), there, bridge.Linux, map[string]bridge.Target{
			bridge.Egress: bridge.Socket(egresssocket.Control(linux)),
			bridge.Lists:  bridge.Files(t.TempDir(), egresssocket.Sockets(linux)),
		}, quiet)
		assert.NoError(t, err)
		joined <- b
	}()
	b, err := bridge.Join(t.Context(), pc, bridge.PC, f.Targets(), quiet)
	require.NoError(t, err)
	end := <-joined
	require.NotNil(t, end)
	offered := make(chan struct{})
	go func() { defer close(offered); assert.NoError(t, b.Offer(context.Background(), f)) }()
	cut = func() { _, _ = b.Close(), end.Close(); <-offered }
	t.Cleanup(cut)
	require.Eventually(t, func() bool { _, err := os.Stat(f.Egress()); return err == nil }, 5*time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool { return f.Remove(t.Context(), "models-listed") == nil }, 5*time.Second, 10*time.Millisecond)
	return f, cut
}

// The daemon of garam's Linux reads there what the app says on the PC, and
// the bots' requests get their keys from the Linux's gateway.
func TestInLinux_GivesTheLinuxTheTableAndTheBotsFiles(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, cut := inLinux(t, linux)
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	ready, err := g.Ready(t.Context())
	require.NoError(t, err)
	require.True(t, ready)

	key, web := modelKey("ann"), httpSecret("web", "bob", "web.invalid")
	left, err := g.Set(t.Context(), []secret.Copy{key, web}, map[string][]string{"ann": {"errand-1"}})
	require.NoError(t, err)
	require.Empty(t, left)
	for _, bot := range []string{"ann", "errand-1"} {
		status, said := ask(t, linux, bot, key.Binding.Gateway, key.Binding.Placeholder)
		assert.Equal(t, http.StatusBadGateway, status, said)
		models, err := egresssocket.ReadModels(linux, bot)
		require.NoError(t, err)
		require.Len(t, models, 1)
		assert.Equal(t, key.Binding.Placeholder, models[0].Placeholder)
	}
	hosts, err := egresssocket.ReadHosts(linux, "bob")
	require.NoError(t, err)
	assert.Equal(t, []string{"web.invalid"}, hosts)
	ca, err := egresssocket.ReadCA(linux, "bob")
	require.NoError(t, err)
	assert.Contains(t, ca, "BEGIN CERTIFICATE")
	listed := func() bool {
		is, err := egresssocket.ModelsListed(linux)
		require.NoError(t, err)
		return is
	}
	assert.True(t, listed())
	// A list that is not written has none count as written.
	unwritten := egresssocket.HostsFile(copied, "bob")
	require.NoError(t, os.Remove(unwritten))
	require.NoError(t, os.Mkdir(unwritten, 0o700))
	require.Error(t, g.Again(t.Context()))
	assert.False(t, listed())
	require.NoError(t, os.Remove(unwritten))
	require.NoError(t, g.Again(t.Context()))
	assert.True(t, listed())
	require.NoError(t, g.UnlistModelKeys(t.Context()))
	assert.False(t, listed())

	// The app that follows knows of what the one before it gave.
	setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{key})
	assert.True(t, listed())
	for _, path := range []string{egresssocket.HostsFile(linux, "bob"), egresssocket.CAFile(linux, "bob"), egresssocket.Proxy(linux, "bob"),
		egresssocket.ModelsFile(linux, "errand-1"), egresssocket.LLM(linux, "errand-1")} {
		_, err := os.Lstat(path)
		require.ErrorIs(t, err, os.ErrNotExist, path)
	}
	status, _ := ask(t, linux, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status)

	// What cannot be reached may hold every copy still.
	cut()
	_, err = g.Ready(t.Context())
	require.ErrorIs(t, err, egress.ErrUnreachable)
	_, err = g.Drop(t.Context(), "claude", "ann")
	require.ErrorIs(t, err, egress.ErrUnreachable)
	_, err = egress.NewInLinux(copied, f, confirmed).Drop(t.Context(), "claude", "ann")
	require.ErrorIs(t, err, egress.ErrUnreachable)
	require.ErrorIs(t, g.UnlistModelKeys(t.Context()), egress.ErrUnreachable)
	require.ErrorIs(t, g.HoldNoModelKeys(t.Context()), egress.ErrUnreachable)
	require.ErrorIs(t, egress.NewInLinux(gatewayDir(t), f, confirmed).HoldNoModelKeys(t.Context()), egress.ErrUnreachable, "a list that is given")
	_, err = g.Usage(t.Context(), copied, "", 0)
	require.ErrorIs(t, err, egress.ErrUnreachable)
}

// The gateway of garam's Linux holds its table in memory, so the app gives
// it anew to each one that starts, and once.
func TestInLinux_FollowsEachStartOfTheGateway(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, _ := inLinux(t, linux)
	l, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	ups := make(chan bool, 8)
	ctx, stop := context.WithCancel(t.Context())
	kept := make(chan struct{})
	go func() { defer close(kept); l.Keep(ctx, func(_ context.Context, again bool) { ups <- again }) }()
	next := func() bool {
		select {
		case again := <-ups:
			return again
		case <-time.After(20 * time.Second):
			t.Fatal("nothing was said of a gateway that started")
			return false
		}
	}
	end := sluiceIn(t, linux)
	assert.False(t, next())
	// It closes a connection that asks nothing after five seconds.
	time.Sleep(7 * time.Second)
	assert.Empty(t, ups, "the same gateway")
	end()
	sluiceIn(t, linux)
	assert.True(t, next())
	stop()
	select {
	case <-kept:
	case <-time.After(5 * time.Second):
		t.Fatal("it goes on")
	}
}
