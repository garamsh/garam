//go:build linux

// These tests run both ends of the bridge, and the one in garam's Linux
// goes by the clocks of Linux.

package egress_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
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
	t.Cleanup(egress.ReleaseIs("")) // what the tests' gateway says of itself
	f = bridge.Folder(gatewayDir(t))
	return f, joined(t, f, bridge.Socket(egresssocket.Control(linux)), take)
}

// joined joins the app's folder f to a Linux that answers for its gateway
// by gateway and takes lists by take, and answers what cuts the bridge.
func joined(t *testing.T, f bridge.Folder, gateway, take bridge.Target) (cut func()) {
	t.Helper()
	quiet := slog.New(slog.DiscardHandler)
	pc, there := net.Pipe()
	ends := make(chan *bridge.Bridge, 1)
	go func() {
		b, err := bridge.Join(context.Background(), there, bridge.Linux, map[string]bridge.Target{
			bridge.Egress: gateway,
			bridge.Lists:  take,
		}, quiet)
		assert.NoError(t, err)
		ends <- b
	}()
	b, err := bridge.Join(t.Context(), pc, bridge.PC, f.Targets(), quiet)
	require.NoError(t, err)
	end := <-ends
	require.NotNil(t, end)
	offered := make(chan struct{})
	go func() { defer close(offered); assert.NoError(t, b.Offer(context.Background(), f)) }()
	cut = func() { _, _ = b.Close(), end.Close(); <-offered }
	t.Cleanup(cut)
	require.Eventually(t, func() bool { _, err := os.Stat(f.Egress()); return err == nil }, 5*time.Second, 10*time.Millisecond)
	require.Eventually(t, func() bool { return f.Remove(t.Context(), "models-listed") == nil }, 5*time.Second, 10*time.Millisecond)
	return cut
}

// The bridge has the gateway of garam's Linux end once the app has been
// gone for its lease, and the same app, back, gives its table to the one
// that started in its place.
func TestInLinux_GivesItsTableAgainOnceTheBridgeEndedTheGateway(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(linux), 0o700))
	t.Cleanup(egress.LinuxAt(egresssocket.Sockets(linux)))
	t.Cleanup(egress.ReleaseIs(""))
	f := bridge.Folder(gatewayDir(t))
	var mu sync.Mutex
	stopGateway := sluiceIn(t, linux)
	var ended atomic.Int32
	// What the bridge's command does: the manager starts the gateway again.
	lease := bridge.NewLease(t.Context(), time.Second, func(context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		stopGateway()
		stopGateway = sluiceIn(t, linux)
		ended.Add(1)
		return nil
	}, slog.New(slog.DiscardHandler))
	gateway := lease.Hold(bridge.Socket(egresssocket.Control(linux)))
	files := bridge.Files(t.TempDir(), egresssocket.Sockets(linux))
	cut := joined(t, f, gateway, files)

	l, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	key := modelKey("ann")
	ups := make(chan bool, 8)
	ctx, stop := context.WithCancel(t.Context())
	kept := make(chan struct{})
	go func() {
		defer close(kept)
		l.Keep(ctx, func(ctx context.Context, again bool) {
			_, err := g.Set(ctx, []secret.Copy{key}, nil)
			assert.NoError(t, err)
			ups <- again
		})
	}()
	t.Cleanup(func() { stop(); <-kept })
	next := func() bool {
		select {
		case again := <-ups:
			return again
		case <-time.After(20 * time.Second):
			t.Fatal("no table was given")
			return false
		}
	}
	assert.False(t, next())
	time.Sleep(2500 * time.Millisecond)
	require.Zero(t, ended.Load(), "ended with its app there")

	cut()
	require.Eventually(t, func() bool { return ended.Load() == 1 }, 20*time.Second, 10*time.Millisecond)
	time.Sleep(2500 * time.Millisecond)
	require.EqualValues(t, 1, ended.Load(), "ended over and over with no app")
	joined(t, f, gateway, files)
	assert.True(t, next())
	code, said := ask(t, linux, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, code, said)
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

// A Linux that is off holds nothing, and one that does not answer may.
func TestInLinux_TakesBackFromALinuxThatIsOff(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, cut := inLinux(t, linux)
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	work := filepath.Join(t.TempDir(), "work.img")
	require.NoError(t, os.WriteFile(work, nil, 0o600))
	stopped, err := f.Runs(t.Context(), work)
	require.NoError(t, err)
	setAll(t, egress.NewInLinux(copied, f, confirmed), []secret.Copy{modelKey("ann")})
	cut()

	g := egress.NewInLinux(copied, f, confirmed)
	calls := map[string]func() error{
		"ready":  func() error { _, err := g.Ready(t.Context()); return err },
		"usage":  func() error { _, err := g.Usage(t.Context(), copied, "e", 0); return err },
		"leave":  func() error { return g.Leave(t.Context(), nil, nil) },
		"unlist": func() error { return g.UnlistModelKeys(t.Context()) },
	}
	for name, call := range calls {
		require.ErrorIs(t, call(), egress.ErrUnreachable, name)
	}
	assert.FileExists(t, egresssocket.ModelsFile(copied, "ann"))

	require.NoError(t, stopped())
	for name, call := range calls {
		require.NoError(t, call(), name)
	}
	ready, err := g.Ready(t.Context())
	require.NoError(t, err)
	assert.False(t, ready)
	assert.False(t, listedIn(t, copied))
	_, err = g.Set(t.Context(), nil, nil)
	require.ErrorIs(t, err, egress.ErrUnreachable, "nothing is given to one that is off")
	require.ErrorIs(t, err, egress.ErrNotRunning)
	require.ErrorIs(t, g.HoldNoModelKeys(t.Context()), egress.ErrUnreachable)
	assert.NoFileExists(t, egresssocket.ModelsFile(copied, "ann"))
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

// A gateway of another release is given a table without the word of
// where a secret is put in, which one before it refuses whole.
func TestInLinux_SaysToAGatewayOfAnotherReleaseNothingOfWhereASecretIsPutIn(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, _ := inLinux(t, linux)
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	c := serve(t, linux, key)
	_, err = egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	setAll(t, g, []secret.Copy{httpSecret("web", "ann", "web.invalid")})
	require.Len(t, c.table.Secrets, 1)
	require.True(t, c.table.Secrets[0].Anywhere, "control: the app's own release is told")

	t.Cleanup(egress.ReleaseIs("v9"))
	require.NoError(t, g.Again(t.Context()))

	require.Len(t, c.table.Secrets, 1)
	assert.False(t, c.table.Secrets[0].Anywhere)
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

// late puts a gateway's control socket behind one that holds the next table
// back from it once held is called, as a Linux that stands still does. The
// table arrives right before the one after it, or once arrives is called
// where that is said to be later.
func late(t *testing.T, gateway, linux string, later bool) (held func(), arrives func() int) {
	t.Helper()
	var mu sync.Mutex
	var next bool
	var waits []byte
	to := by(egresssocket.Control(gateway))
	send := func(method, path string, body []byte) (int, []byte) {
		r, err := http.NewRequestWithContext(context.Background(), method, "http://gateway"+path, bytes.NewReader(body))
		require.NoError(t, err)
		a, err := to.Do(r)
		require.NoError(t, err)
		defer func() { _ = a.Body.Close() }()
		said, err := io.ReadAll(a.Body)
		require.NoError(t, err)
		return a.StatusCode, said
	}
	arrive := func() int {
		body := waits
		waits = nil
		status, _ := send(http.MethodPut, "/v1/table", body)
		return status
	}
	require.NoError(t, os.MkdirAll(egresssocket.Sockets(linux), 0o700))
	l, err := net.Listen("unix", egresssocket.Control(linux))
	require.NoError(t, err)
	s := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		if r.Method == http.MethodPut && next {
			next, waits = false, body
			mu.Unlock()
			<-r.Context().Done()
			return
		}
		defer mu.Unlock()
		if r.Method == http.MethodPut && waits != nil && !later {
			assert.Equal(t, http.StatusNoContent, arrive())
		}
		status, said := send(r.Method, r.URL.RequestURI(), body)
		w.WriteHeader(status)
		_, _ = w.Write(said)
	})}
	go func() { _ = s.Serve(l) }()
	t.Cleanup(func() { _ = s.Close() })
	return func() { mu.Lock(); defer mu.Unlock(); next = true }, func() int { mu.Lock(); defer mu.Unlock(); return arrive() }
}

// A key that was taken back does not come back with a table that was given
// up before, whichever of the two garam's Linux takes first.
func TestInLinux_TakesNoTableThatWasGivenUpAfterOneThatCameLater(t *testing.T) {
	for name, after := range map[string]bool{"after": true, "before": false} {
		t.Run(name, func(t *testing.T) {
			gateway, linux, copied := gatewayDir(t), gatewayDir(t), gatewayDir(t)
			sluiceIn(t, gateway)
			held, arrives := late(t, gateway, linux, after)
			f, _ := inLinux(t, linux)
			_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
			require.NoError(t, err)
			g := egress.NewInLinux(copied, f, confirmed)
			key := modelKey("ann")

			held()
			egress.Limit(g, 500*time.Millisecond)
			_, err = g.Set(t.Context(), []secret.Copy{key}, nil)
			require.ErrorIs(t, err, egress.ErrUnreachable)
			egress.Limit(g, 5*time.Second)
			took, err := g.Drop(t.Context(), "claude", "ann")
			require.NoError(t, err)
			require.True(t, took)
			if after {
				assert.Equal(t, http.StatusPreconditionFailed, arrives())
			}
			assert.NoFileExists(t, egresssocket.LLM(linux, "ann"))
			setAll(t, g, []secret.Copy{key})
			assert.FileExists(t, egresssocket.ModelsFile(linux, "ann"))
		})
	}
}

// A gateway of another release than the app's goes on with what it has,
// is given nothing more, and has what it has taken back.
func TestInLinux_GivesAGatewayOfAnotherReleaseNothingNew(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, _ := inLinux(t, linux)
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	key, web := modelKey("ann"), httpSecret("web", "bob", "web.invalid")
	setAll(t, g, []secret.Copy{key})

	t.Cleanup(egress.ReleaseIs("v9"))
	_, err = g.Set(t.Context(), []secret.Copy{key, web}, nil)
	require.ErrorIs(t, err, egress.ErrOtherRelease)
	assert.NoFileExists(t, egresssocket.HostsFile(linux, "bob"))
	status, _ := ask(t, linux, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusBadGateway, status, "it goes on with its key")

	setAll(t, g, []secret.Copy{key})
	require.NoError(t, g.Pause(t.Context(), map[string]time.Time{key.Binding.Gateway: tomorrow}))
	status, _ = ask(t, linux, "ann", key.Binding.Gateway, key.Binding.Placeholder)
	assert.Equal(t, http.StatusTooManyRequests, status, "it is paused")
	took, err := g.Drop(t.Context(), "claude", "ann")
	require.NoError(t, err)
	assert.True(t, took)
	assert.NoFileExists(t, egresssocket.LLM(linux, "ann"))
	_, err = g.Set(t.Context(), []secret.Copy{key}, nil)
	require.ErrorIs(t, err, egress.ErrOtherRelease, "what was taken back is new")

	// Nor is an address inside a network, which the owner confirms now.
	var home []netip.Addr
	g = egress.NewInLinux(copied, f, func(context.Context, string) ([]netip.Addr, error) { return home, nil })
	egress.ReleaseIs("")
	setAll(t, g, []secret.Copy{web})
	egress.ReleaseIs("v9")
	require.NoError(t, g.Again(t.Context()))
	home = addresses("10.1.2.3")
	require.ErrorIs(t, g.Again(t.Context()), egress.ErrOtherRelease)

	// An app that knows nothing of what the Linux holds has it hold nothing.
	require.NoError(t, egress.NewInLinux(gatewayDir(t), f, confirmed).Leave(t.Context(), nil, nil))
}

// A table that takes something away and gives something new is not one
// another release is given: what it holds is taken back whole.
func TestInLinux_TakesAllBackWhereAnotherReleaseCannotBeGivenWhatWasRevoked(t *testing.T) {
	linux, copied := gatewayDir(t), gatewayDir(t)
	f, _ := inLinux(t, linux)
	sluiceIn(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	told := 0
	g.OnNotTakenBack(func() { told++ })
	key, web := modelKey("ann"), httpSecret("web", "bob", "web.invalid")
	setAll(t, g, []secret.Copy{key})

	t.Cleanup(egress.ReleaseIs("v9"))
	_, err = g.Set(t.Context(), []secret.Copy{web}, nil)

	require.ErrorIs(t, err, egress.ErrOtherRelease)
	assert.NoFileExists(t, egresssocket.LLM(linux, "ann"), "the key that was taken away is gone")
	assert.Zero(t, told, "it was taken back")
}

// A Linux that runs and does not answer may hold what was revoked, which
// is told, and TakeBack says so until it took it.
func TestInLinux_TellsOfWhatAGatewayThatDoesNotAnswerStillHolds(t *testing.T) {
	gateway, linux, copied := gatewayDir(t), gatewayDir(t), gatewayDir(t)
	sluiceIn(t, gateway)
	held, _ := late(t, gateway, linux, true)
	f, _ := inLinux(t, linux)
	_, err := egress.NewLinux(copied, f, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	g := egress.NewInLinux(copied, f, confirmed)
	told := 0
	g.OnNotTakenBack(func() { told++ })
	setAll(t, g, []secret.Copy{modelKey("ann")})
	require.Zero(t, told)

	held()
	egress.Limit(g, 500*time.Millisecond)
	_, err = g.Drop(t.Context(), "claude", "ann")

	require.ErrorIs(t, err, egress.ErrUnreachable)
	assert.Equal(t, 1, told)
	egress.Limit(g, 5*time.Second)
	require.NoError(t, g.TakeBack(t.Context()))
	assert.Equal(t, 1, told)
}
