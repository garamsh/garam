//go:build unix

// These tests run sluice, which is not built for Windows, where
// internal/bridge opens no folder yet either.

package egress_test

import (
	"bufio"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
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
// answers what cuts the bridge. Where instead answers a target, that takes
// a list in place of the Linux.
func inLinux(t *testing.T, linux string, instead ...func() bridge.Target) (f bridge.Folder, cut func()) {
	t.Helper()
	files := bridge.Files(t.TempDir(), egresssocket.Sockets(linux))
	take := func(ctx context.Context, c net.Conn) error {
		for _, of := range instead {
			if other := of(); other != nil {
				return other(ctx, c)
			}
		}
		return files(ctx, c)
	}
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(linux), 0o700))
	t.Cleanup(egress.LinuxAt(egresssocket.Sockets(linux)))
	f = bridge.Folder(gatewayDir(t))
	quiet := slog.New(slog.DiscardHandler)
	pc, there := net.Pipe()
	joined := make(chan *bridge.Bridge, 1)
	go func() {
		b, err := bridge.Join(context.Background(), there, bridge.Linux, map[string]bridge.Target{
			bridge.Egress: bridge.Socket(egresssocket.Control(linux)),
			bridge.Lists:  take,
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
	listed := func() bool { return listedIn(t, linux) }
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

// listedIn says whether the lists of model keys count as written in dir.
func listedIn(t *testing.T, dir string) bool {
	t.Helper()
	is, err := egresssocket.ModelsListed(dir)
	require.NoError(t, err)
	return is
}

// A holder that stands still takes a connection all the same, and a key
// that is taken back would wait behind it.
func TestInLinux_WaitsForNoHolderThatDoesNotAnswer(t *testing.T) {
	f := bridge.Folder(gatewayDir(t))
	l, err := net.Listen("unix", filepath.Join(string(f), bridge.Lists))
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	copied := gatewayDir(t)
	require.NoError(t, os.Mkdir(egresssocket.Sockets(copied), 0o700))
	require.NoError(t, egresssocket.WriteModels(copied, "ann", []egresssocket.Model{{Provider: "anthropic", Secret: "g", Placeholder: "p"}}))
	for name, call := range map[string]func(*egress.Gateway) error{
		"unlist": func(g *egress.Gateway) error { return g.UnlistModelKeys(ctx) },
		"hold":   func(g *egress.Gateway) error { return g.HoldNoModelKeys(ctx) },
		"set":    func(g *egress.Gateway) error { _, err := g.Set(ctx, nil, nil); return err },
	} {
		for _, dir := range []string{copied, gatewayDir(t)} {
			g := egress.NewInLinux(dir, f, confirmed)
			egress.Limit(g, 100*time.Millisecond)
			require.ErrorIs(t, call(g), egress.ErrUnreachable, name)
		}
	}
	assert.NoError(t, ctx.Err(), "each ended by itself")
}

// The Linux may stand still after it took the table.
func TestInLinux_WaitsForNoListThatIsNotTaken(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	var before atomic.Int32
	before.Store(1 << 20)
	f, _ := inLinux(t, linux, func() bridge.Target {
		if before.Add(-1) >= 0 {
			return nil
		}
		return func(ctx context.Context, _ net.Conn) error { <-ctx.Done(); return ctx.Err() }
	})
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	egress.Limit(g, time.Second)
	stood := 0
	// The first takes the mark back.
	for lists := int32(1); ; lists++ {
		before.Store(lists)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		_, err := g.Set(ctx, []secret.Copy{modelKey("ann")}, nil)
		assert.NoError(t, ctx.Err(), "it ended by itself after %d", lists)
		cancel()
		if err == nil {
			break
		}
		stood++
		require.ErrorIs(t, err, egress.ErrUnreachable)
		assert.False(t, listedIn(t, linux))
	}
	assert.Greater(t, stood, 2)
}

// What went wrong on the way goes to the log and the screen.
func TestInLinux_NamesNoFolderOfTheOwners(t *testing.T) {
	f := bridge.Folder(filepath.Join(gatewayDir(t), "a person"))
	g := egress.NewInLinux(gatewayDir(t), f, confirmed)
	says := func(what string) {
		t.Helper()
		err := g.UnlistModelKeys(t.Context())
		require.ErrorIs(t, err, egress.ErrUnreachable)
		assert.Contains(t, err.Error(), what)
		assert.NotContains(t, err.Error(), "person")
	}
	says("no such file")
	require.NoError(t, os.Mkdir(string(f), 0o700))
	says("no such file")
	require.NoError(t, os.Chmod(string(f), 0o755)) //nolint:gosec // what is refused
	says("open to other accounts")
}

// A folder that is synced or on a disk of another system gets files of
// others.
func TestInLinux_AsksTheLinuxForNoFileThatIsNotTheApps(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	refuse := false
	f, _ := inLinux(t, linux, func() bridge.Target {
		if !refuse {
			return nil
		}
		return func(_ context.Context, c net.Conn) error {
			_, err := bufio.NewReader(c).ReadString('\n')
			_, _ = c.Write([]byte("-"))
			return err
		}
	})
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	var strange []string
	for _, name := range []string{"._" + egresssocket.ID("ann") + ".models", egresssocket.ID("ann") + " (1).hosts", "x.ca", "x.llm"} {
		path := filepath.Join(egresssocket.Sockets(copied), name)
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		strange = append(strange, path)
	}
	require.NoError(t, egress.NewInLinux(copied, f, confirmed).Leave(t.Context(), nil, nil))
	made, err := filepath.Glob(filepath.Join(egresssocket.Sockets(linux), "x.*"))
	require.NoError(t, err)
	assert.Empty(t, made, "a workspace of a name that is no bot's")
	setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{modelKey("ann")})
	assert.True(t, listedIn(t, linux))
	for _, path := range strange {
		_, err := os.Lstat(path)
		require.ErrorIs(t, err, os.ErrNotExist)
	}

	// A Linux that takes no list at all says the same of a name of the app's
	// as of a strange one, and has what it had.
	refuse = true
	require.ErrorIs(t, egress.NewInLinux(copied, f, confirmed).HoldNoModelKeys(t.Context()), egress.ErrUnreachable)
	models, err := egresssocket.ReadModels(copied, "ann")
	require.NoError(t, err)
	assert.Len(t, models, 1, "the copy says that the Linux may hold it")
}

// The app's folder may be removed while garam's Linux goes on, and then
// says nothing of what it holds.
func TestInLinux_TakesALostCopyForNoEmptyGateway(t *testing.T) {
	for file, call := range map[string]func(*egress.Gateway) error{
		"granted": func(g *egress.Gateway) error {
			return g.Leave(t.Context(), []string{modelKey("ann").Binding.Gateway}, nil)
		},
		"addresses": func(g *egress.Gateway) error { return g.Again(t.Context()) },
	} {
		linux, copied := gatewayDir(t), gatewayDir(t)
		f, _ := inLinux(t, linux)
		key, err := ecdh.X25519().GenerateKey(rand.Reader)
		require.NoError(t, err)
		c := serve(t, linux, key)
		_, err = egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
		require.NoError(t, err)
		at := filepath.Join(copied, file)
		setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{modelKey("ann")})
		require.NoError(t, call(egress.NewInLinux(copied, f, confirmed)))
		require.Len(t, c.table.Secrets, 1, "control: the copy says that nothing goes")

		require.NoError(t, os.Remove(at))
		c.taking = func() { assert.NoFileExists(t, at, "it would not say what the gateway held before") }
		setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{modelKey("ann")})
		assert.FileExists(t, at)
		c.taking = nil

		require.NoError(t, os.Remove(at))
		require.NoError(t, call(egress.NewInLinux(copied, f, confirmed)))
		assert.Empty(t, c.table.Secrets, file)
	}
}

// A Linux that starts anew has none of the files, and the mark comes back
// after them.
func TestInLinux_GivesALinuxThatStartedAnewEveryFileBeforeTheMark(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	var lists atomic.Int32
	f, _ := inLinux(t, linux, func() bridge.Target {
		lists.Add(1)
		assert.False(t, listedIn(t, linux), "a list after the mark")
		return nil
	})
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	key, web := modelKey("ann"), httpSecret("web", "bob", "web.invalid")
	end := sluiceIn(t, linux)
	_, err = g.Set(t.Context(), []secret.Copy{key, web}, map[string][]string{"ann": {"errand-1"}})
	require.NoError(t, err)
	require.True(t, listedIn(t, linux))

	end()
	require.NoError(t, os.RemoveAll(egresssocket.Sockets(linux)))
	require.NoError(t, os.Mkdir(egresssocket.Sockets(linux), 0o700))
	sluiceIn(t, linux)
	lists.Store(0)
	require.NoError(t, g.Again(t.Context()))
	assert.Greater(t, lists.Load(), int32(5))
	assert.True(t, listedIn(t, linux))
	for _, bot := range []string{"ann", "errand-1"} {
		models, err := egresssocket.ReadModels(linux, bot)
		require.NoError(t, err)
		assert.Len(t, models, 1)
		status, said := ask(t, linux, bot, key.Binding.Gateway, key.Binding.Placeholder)
		assert.Equal(t, http.StatusBadGateway, status, said)
	}
	hosts, err := egresssocket.ReadHosts(linux, "bob")
	require.NoError(t, err)
	assert.Equal(t, []string{"web.invalid"}, hosts)
	ca, err := egresssocket.ReadCA(linux, "bob")
	require.NoError(t, err)
	assert.Contains(t, ca, "BEGIN CERTIFICATE")
}

// The bridge may end after any of the files.
func TestInLinux_MarksNothingWhereTheBridgeEndsAmongTheFiles(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	var left atomic.Int32
	left.Store(1 << 20)
	f, _ := inLinux(t, linux, func() bridge.Target {
		if left.Add(-1) >= 0 {
			return nil
		}
		return func(context.Context, net.Conn) error { return errors.New("the bridge ended") }
	})
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g, key := egress.NewInLinux(copied, f, confirmed), modelKey("ann")
	cut := 0
	// The first takes the mark back.
	for lists := int32(1); ; lists++ {
		left.Store(1 << 20)
		setAll(t, g, []secret.Copy{httpSecret("web", "bob", "web.invalid")})
		require.True(t, listedIn(t, linux))
		left.Store(lists)
		_, err := g.Set(t.Context(), []secret.Copy{key}, map[string][]string{"ann": {"errand-1"}})
		if err == nil {
			break
		}
		cut++
		require.ErrorIs(t, err, egress.ErrUnreachable)
		assert.False(t, listedIn(t, linux), "cut after %d", lists)
		status, said := ask(t, linux, "ann", key.Binding.Gateway, key.Binding.Placeholder)
		assert.Equal(t, http.StatusBadGateway, status, "the table went in: %s", said)
	}
	assert.Greater(t, cut, 5)
	assert.True(t, listedIn(t, linux))
}

// An app may end between the copy and the Linux, giving or taking back.
func TestInLinux_GoesOnWhereAnAppEndedBetweenTheCopyAndTheLinux(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, _ := inLinux(t, linux)
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	ann, bob := modelKey("ann"), modelKey("bob")
	setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{ann, bob})
	require.NoError(t, egresssocket.WriteModels(copied, "cat", []egresssocket.Model{{Provider: "anthropic", Secret: "g", Placeholder: "p"}}))
	require.NoError(t, os.Remove(egresssocket.ModelsFile(linux, "bob")), "it was taken back there alone")
	require.NoError(t, os.Remove(egresssocket.ModelsFile(linux, "ann")), "and so was one that the bot has again")

	setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{ann})
	assert.True(t, listedIn(t, linux))
	for _, dir := range []string{copied, linux} {
		assert.FileExists(t, egresssocket.ModelsFile(dir, "ann"))
		assert.NoFileExists(t, egresssocket.ModelsFile(dir, "bob"))
		assert.NoFileExists(t, egresssocket.ModelsFile(dir, "cat"))
	}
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
	time.Sleep(2500 * time.Millisecond)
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
