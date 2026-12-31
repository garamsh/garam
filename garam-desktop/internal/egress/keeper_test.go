//go:build linux

// A Keeper runs on a Linux PC alone, and reads /proc for the connections
// of its gateway.

package egress_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/egress"
	"github.com/garamsh/garam/garam-desktop/internal/secret"
)

const soon, step = 20 * time.Second, 10 * time.Millisecond

// pc is a person's PC with the programs of two releases of the gateway
// and what systemd runs.
type pc struct {
	t        *testing.T
	home     string
	programs [2]string
	units    sync.WaitGroup
	ctx      context.Context

	mu    sync.Mutex
	stops map[string]context.CancelFunc
}

func newPC(t *testing.T, alone time.Duration) *pc {
	t.Helper()
	t.Cleanup(egress.Hurry(alone, 5*time.Second))
	out, err := exec.Command("go", "tool", "-n", "sluice").Output()
	require.NoError(t, err)
	p := &pc{t: t, home: gatewayDir(t), stops: map[string]context.CancelFunc{}}
	p.programs[0] = strings.TrimSpace(string(out))
	raw, err := os.ReadFile(p.programs[0])
	require.NoError(t, err)
	p.programs[1] = filepath.Join(t.TempDir(), "sluice")
	require.NoError(t, os.WriteFile(p.programs[1], append(raw, "another"...), 0o700)) //nolint:gosec // it is run
	ctx, end := context.WithCancel(context.Background())
	p.ctx = ctx
	t.Cleanup(func() { end(); p.units.Wait() })
	return p
}

// unit is systemctl for the keeper of the generation dir.
func (p *pc) unit(program, dir string) func(context.Context, string) error {
	return func(_ context.Context, verb string) error {
		p.mu.Lock()
		defer p.mu.Unlock()
		if verb == "stop" {
			if stop := p.stops[dir]; stop != nil {
				stop()
			}
			return nil
		}
		if p.stops[dir] != nil {
			return nil
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		keeper, err := egress.NewKeeper(program, dir, slog.New(slog.DiscardHandler))
		if err != nil {
			return err
		}
		ctx, stop := context.WithCancel(p.ctx)
		p.stops[dir] = stop
		p.units.Go(func() {
			if err := keeper.Run(ctx); err != nil {
				p.t.Error(err)
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			delete(p.stops, dir)
		})
		return nil
	}
}

// running are how many keepers run.
func (p *pc) running() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.stops)
}

// app is one start of the app.
type app struct {
	*egress.Runner
	pc  *pc
	end func()
	// ups receives the again of each start of the gateway.
	ups chan bool
}

func (p *pc) app(release int, unit func(ctx context.Context, verb string) error) *app {
	p.t.Helper()
	r, err := egress.NewRunner(p.programs[release], p.home, "1.0.0", false, slog.New(slog.DiscardHandler))
	require.NoError(p.t, err)
	r.UnitBy(unit)
	ctx, stop := context.WithCancel(context.Background())
	a := &app{Runner: r, pc: p, ups: make(chan bool, 10)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.Keep(ctx, func(_ context.Context, again bool) { a.ups <- again })
	}()
	a.end = func() { stop(); <-done }
	p.t.Cleanup(a.end)
	return a
}

// kept is app under a keeper.
func (p *pc) kept(release int) *app {
	p.t.Helper()
	program, err := os.Open(p.programs[release])
	require.NoError(p.t, err)
	defer func() { _ = program.Close() }()
	name, err := egress.GenerationOf(program)
	require.NoError(p.t, err)
	return p.app(release, p.unit(p.programs[release], filepath.Join(p.home, name)))
}

// up waits until the gateway answers.
func (a *app) up() (again bool) {
	a.pc.t.Helper()
	select {
	case again = <-a.ups:
	case <-time.After(soon):
		a.pc.t.Fatal("the gateway did not answer")
	}
	return again
}

// serves gives the gateway its table, as the hub does, and takes the
// bots over.
func (a *app) serves(copies ...secret.Copy) {
	a.pc.t.Helper()
	setAll(a.pc.t, egress.New(a.Dir(), confirmed), copies)
	require.NoError(a.pc.t, a.Synced(true))
}

// open is a bot's connection to its model that stays open.
type open struct {
	conn   net.Conn
	reader *bufio.Reader
}

func (p *pc) open(bot string) *open {
	p.t.Helper()
	conn, err := net.Dial("unix", egresssocket.LLM(p.home, bot))
	require.NoError(p.t, err)
	p.t.Cleanup(func() { _ = conn.Close() })
	return &open{conn, bufio.NewReader(conn)}
}

// asks asks the model once more over the same connection.
func (o *open) asks(key secret.Copy) (string, error) {
	_ = o.conn.SetDeadline(time.Now().Add(soon))
	body := `{"model":"m"}`
	r, err := http.NewRequest(http.MethodPost, egresssocket.LLMURL(key.Binding.Gateway)+"v1/messages", strings.NewReader(body)) //nolint:noctx // the connection has a deadline
	if err != nil {
		return "", err
	}
	r.Header.Set("X-Api-Key", key.Binding.Placeholder)
	if err := r.Write(o.conn); err != nil {
		return "", err
	}
	a, err := http.ReadResponse(o.reader, r)
	if err != nil {
		return "", err
	}
	said, err := io.ReadAll(a.Body)
	return string(said), errors.Join(err, a.Body.Close())
}

const carried = "did not resolve"

func TestKeeper_GoesOnWhileTheAppIsReplaced(t *testing.T) {
	p := newPC(t, soon)
	key := modelKey("ann")
	before := p.kept(0)
	assert.False(t, before.up())
	before.serves(key)
	assert.False(t, before.CutsWork(t.Context()))
	bot := p.open("ann")
	said, err := bot.asks(key)
	require.NoError(t, err)
	require.Contains(t, said, carried)

	before.end()
	require.NoError(t, before.Leave())
	said, err = bot.asks(key)
	require.NoError(t, err, "no app is there")
	assert.Contains(t, said, carried)

	next := p.kept(0)
	assert.Equal(t, before.Dir(), next.Dir())
	assert.False(t, next.up())
	next.serves(key)
	said, err = bot.asks(key)
	require.NoError(t, err, "the same table was put again")
	assert.Contains(t, said, carried)

	next.end()
	require.NoError(t, next.End())
	require.Eventually(t, func() bool { return p.running() == 0 }, soon, step, "a quit ends it")
	_, err = bot.asks(key)
	assert.Error(t, err)
}

func TestKeeper_AnotherReleaseOfTheGatewayStartsBesideTheOneInUse(t *testing.T) {
	p := newPC(t, soon)
	key := modelKey("ann")
	before := p.kept(0)
	before.up()
	before.serves(key)
	bot := p.open("ann")
	_, err := bot.asks(key)
	require.NoError(t, err)
	before.end()
	require.NoError(t, before.Leave())

	next := p.kept(1)
	next.up()
	require.NotEqual(t, before.Dir(), next.Dir())
	at := func() string {
		to, err := filepath.EvalSymlinks(egresssocket.Sockets(p.home))
		require.NoError(t, err)
		return filepath.Dir(to)
	}
	require.NoError(t, next.Synced(false))
	assert.Equal(t, before.Dir(), at(), "it has no table yet")
	next.serves(key)
	assert.Equal(t, next.Dir(), at())
	said, err := p.open("ann").asks(key)
	require.NoError(t, err)
	assert.Contains(t, said, carried)

	time.Sleep(300 * time.Millisecond)
	said, err = bot.asks(key)
	require.NoError(t, err, "a connection stays where it was")
	assert.Contains(t, said, carried)
	assert.Equal(t, 2, p.running())
	require.NoError(t, bot.conn.Close())
	require.Eventually(t, func() bool { return p.running() == 1 }, soon, step, "it ends with its last connection")
	assert.NoDirExists(t, before.Dir())
	assert.DirExists(t, next.Dir())
}

func TestKeeper_WhatWasTakenBackIsLeftToNoConnection(t *testing.T) {
	p := newPC(t, soon)
	ann, bob := modelKey("ann"), modelKey("bob")
	before := p.kept(0)
	before.up()
	before.serves(ann, bob)
	bot := p.open("ann")
	_, err := bot.asks(ann)
	require.NoError(t, err)
	before.end()
	require.NoError(t, before.Leave())

	next := p.kept(1)
	next.up()
	next.serves(ann, bob)
	_, err = bot.asks(ann)
	require.NoError(t, err, "control: it grants the same")
	next.serves(bob)
	_, err = bot.asks(ann)
	require.Error(t, err)
}

// left is a gateway that an app before gave ann's and bob's keys, both
// on a connection that is open, and the app that runs now, which gave
// its own gateway none.
func (p *pc) left(release int) (now *app, ann, bob secret.Copy, bots [2]*open) {
	p.t.Helper()
	ann, bob = modelKey("ann"), modelKey("bob")
	before := p.kept(0)
	before.up()
	before.serves(ann, bob)
	for i, key := range []secret.Copy{ann, bob} {
		bots[i] = p.open(key.Bot)
		said, err := bots[i].asks(key)
		require.NoError(p.t, err)
		require.Contains(p.t, said, carried)
	}
	before.end()
	require.NoError(p.t, before.Leave())
	now = p.kept(release)
	now.up()
	return now, ann, bob, bots
}

// refuses says that no request of the bot's gets its key, on the
// connection it has nor on a new one.
func (p *pc) refuses(bot *open, key secret.Copy) {
	p.t.Helper()
	if said, err := bot.asks(key); err == nil {
		assert.NotContains(p.t, said, carried)
	}
	conn, err := net.Dial("unix", egresssocket.LLM(p.home, key.Bot))
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	if said, err := (&open{conn, bufio.NewReader(conn)}).asks(key); err == nil {
		assert.NotContains(p.t, said, carried)
	}
}

func TestDrop_ByAnAppThatGaveNothingEndsWhatTheAppBeforeGave(t *testing.T) {
	for name, release := range map[string]int{"the same gateway": 0, "another release of it": 1} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, soon)
			now, ann, bob, bots := p.left(release)
			g := egress.New(now.Dir(), confirmed)
			dropped, err := g.Drop(t.Context(), "claude", "ann")
			require.NoError(t, err)
			assert.False(t, dropped)
			p.refuses(bots[0], ann)
			p.refuses(bots[1], bob)

			setAll(t, g, []secret.Copy{bob})
			require.NoError(t, now.Synced(true))
			said, err := p.open("bob").asks(bob)
			require.NoError(t, err)
			assert.Contains(t, said, carried)
		})
	}
}

func TestLeave_EndsWhatTheAppBeforeGaveWhereABotMayNotHaveAllOfIt(t *testing.T) {
	for name, release := range map[string]int{"the same gateway": 0, "another release of it": 1} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, soon)
			now, ann, bob, bots := p.left(release)
			g := egress.New(now.Dir(), confirmed)
			require.NoError(t, g.Leave(t.Context(), []string{ann.Binding.Gateway, bob.Binding.Gateway}, nil))
			said, err := bots[0].asks(ann)
			require.NoError(t, err)
			assert.Contains(t, said, carried)

			require.NoError(t, g.Leave(t.Context(), []string{bob.Binding.Gateway}, nil))
			p.refuses(bots[0], ann)
		})
	}
}

func TestLeave_CountsNoTableThatTheGatewayDidNotTake(t *testing.T) {
	p := newPC(t, soon)
	now, ann, bob, bots := p.left(0)
	g := egress.New(now.Dir(), confirmed)
	ended, end := context.WithCancel(t.Context())
	end()
	_, err := g.Set(ended, []secret.Copy{bob}, nil)
	require.Error(t, err)
	require.NoError(t, g.Leave(t.Context(), []string{bob.Binding.Gateway}, nil))
	p.refuses(bots[0], ann)
}

// The gateway in use can be gone while a bot is at the one before.
func TestDrop_WhereTheGatewayDoesNotRunEndsTheOneBefore(t *testing.T) {
	p := newPC(t, soon)
	now, ann, bob, bots := p.left(1)
	g := egress.New(now.Dir(), confirmed)
	setAll(t, g, []secret.Copy{ann, bob})
	_, err := bots[0].asks(ann)
	require.NoError(t, err, "control: both grant the same")
	now.end()
	require.NoError(t, p.unit("", now.Dir())(t.Context(), "stop"))
	require.Eventually(t, func() bool { return p.running() == 1 }, soon, step)
	dropped, err := g.Drop(t.Context(), "claude", "ann")
	require.NoError(t, err)
	assert.False(t, dropped)
	p.refuses(bots[0], ann)
}

// A key that is used up for the day is left to no gateway of before
// either, where the one in use is gone.
func TestSet_WhereTheGatewayDoesNotRunLeavesASpentKeyToNone(t *testing.T) {
	p := newPC(t, soon)
	now, ann, bob, bots := p.left(1)
	g := egress.New(now.Dir(), confirmed)
	setAll(t, g, []secret.Copy{ann, bob})
	now.end()
	require.NoError(t, p.unit("", now.Dir())(t.Context(), "stop"))
	require.Eventually(t, func() bool { return p.running() == 1 }, soon, step)
	_, err := g.Set(t.Context(), []secret.Copy{ann, bob}, nil)
	require.Error(t, err)
	_, err = bots[0].asks(ann)
	require.NoError(t, err, "control: the one before grants what the bots have")

	ann.SpentUntil = tomorrow
	_, err = g.Set(t.Context(), []secret.Copy{ann, bob}, nil)

	require.Error(t, err)
	p.refuses(bots[0], ann)
}

// What an app before this one paused stays with the gateway that has it,
// though the keyring that has the value is locked now.
func TestLeave_LeavesAKeyThatIsPausedUntilTheDayEnds(t *testing.T) {
	for name, c := range map[string]struct {
		until time.Time
		stays bool
	}{
		"the same day":    {tomorrow, true},
		"another day":     {tomorrow.Add(24 * time.Hour), false},
		"no longer spent": {time.Time{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, soon)
			ann, bob := modelKey("ann"), modelKey("bob")
			ann.SpentUntil = tomorrow
			before := p.kept(0)
			before.up()
			before.serves(ann, bob)
			bot := p.open("bob")
			before.end()
			require.NoError(t, before.Leave())
			now := p.kept(0)
			now.up()

			require.NoError(t, egress.New(now.Dir(), confirmed).Leave(t.Context(), []string{bob.Binding.Gateway},
				map[string]time.Time{ann.Binding.Gateway: c.until}))

			if !c.stays {
				p.refuses(bot, bob)
				return
			}
			said, err := p.open("bob").asks(bob)
			require.NoError(t, err)
			assert.Contains(t, said, carried)
			said, err = p.open("ann").asks(ann)
			require.NoError(t, err)
			assert.Contains(t, said, "used up")
		})
	}
}

// A key is not left paused at a gateway of before beyond what the one in
// use lets the bot have.
func TestKeeper_APausedKeyOfBeforeIsLeftWhereTheBotMayHaveItAll(t *testing.T) {
	for name, c := range map[string]struct {
		now   func(*secret.Copy)
		stays bool
	}{
		"paused until the same time": {func(*secret.Copy) {}, true},
		"with tokens left again":     {func(k *secret.Copy) { k.SpentUntil = time.Time{} }, true},
		"paused for longer":          {func(k *secret.Copy) { k.SpentUntil = tomorrow.Add(24 * time.Hour) }, false},
		"with other models": {func(k *secret.Copy) {
			k.SpentUntil = time.Time{}
			k.LLM = &secret.LLM{Provider: secret.ProviderAnthropic, AllowedModels: []string{"other"}}
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, soon)
			key := modelKey("ann")
			key.SpentUntil = tomorrow
			before := p.kept(0)
			before.up()
			before.serves(key)
			bot := p.open("ann")
			said, err := bot.asks(key)
			require.NoError(t, err)
			require.Contains(t, said, "used up")
			before.end()
			require.NoError(t, before.Leave())

			next := p.kept(1)
			next.up()
			c.now(&key)
			next.serves(key)

			_, err = bot.asks(key)
			assert.Equal(t, c.stays, err == nil, err)
		})
	}
}

// A gateway of a release before v0.1.0-dev.9 refuses a table whole that
// pauses a key, and every bot of the PC would be without its secrets.
func TestSet_GivesNoTableToAGatewayOfAnotherReleaseThatRunsStill(t *testing.T) {
	old := func(t *testing.T, dir string) *atomic.Int32 {
		t.Helper()
		require.NoError(t, os.MkdirAll(egresssocket.Sockets(dir), 0o700))
		l, err := net.Listen("unix", egresssocket.Control(dir))
		require.NoError(t, err)
		l.(*net.UnixListener).SetUnlinkOnClose(false)
		tables := &atomic.Int32{}
		//nolint:gosec // it ends with the test
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut {
				tables.Add(1)
				w.WriteHeader(http.StatusBadRequest)
			}
			_, _ = io.WriteString(w, "{}")
		})}
		go func() { _ = server.Serve(l) }()
		t.Cleanup(func() { _ = server.Close() })
		return tables
	}
	spent, bob := modelKey("ann"), modelKey("bob")
	spent.SpentUntil = tomorrow

	t.Run("in a generation of its own", func(t *testing.T) {
		p := newPC(t, soon)
		before := filepath.Join(p.home, "0a1b2c")
		tables := old(t, before)
		require.NoError(t, os.Symlink("0a1b2c/"+filepath.Base(egresssocket.Sockets(before)), egresssocket.Sockets(p.home)))
		next := p.kept(1)
		next.up()
		next.serves(spent, bob)
		said, err := p.open("bob").asks(bob)
		require.NoError(t, err)
		assert.Contains(t, said, carried)
		assert.Zero(t, tables.Load())
	})
	t.Run("left by an app that was killed", func(t *testing.T) {
		dir := gatewayDir(t)
		tables := old(t, dir)
		sluiceIn(t, dir)
		setAll(t, egress.New(dir, confirmed), []secret.Copy{spent, bob})
		_, said := ask(t, dir, "bob", bob.Binding.Gateway, bob.Binding.Placeholder)
		assert.Contains(t, said, carried)
		assert.Zero(t, tables.Load())
	})
}

// A process of a bot's reads the CA it trusts as it starts.
func TestDrop_ByAnAppThatGaveNothingLeavesEachBotItsCA(t *testing.T) {
	for name, release := range map[string]int{"the same gateway": 0, "another release of it": 1} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, soon)
			gh, bob := httpSecret("gh", "ann", "api.github.com"), modelKey("bob")
			before := p.kept(0)
			before.up()
			before.serves(gh, bob)
			had, err := egresssocket.ReadCA(p.home, "ann")
			require.NoError(t, err)
			require.NotEmpty(t, had)
			before.end()
			require.NoError(t, before.Leave())
			now := p.kept(release)
			now.up()
			for range 2 {
				_, err := egress.New(now.Dir(), confirmed).Drop(t.Context(), "claude", "bob")
				require.NoError(t, err)
			}
			now.serves(gh)
			has, err := egresssocket.ReadCA(p.home, "ann")
			require.NoError(t, err)
			assert.Equal(t, had, has)
		})
	}
}

func TestKeeper_ANarrowerModelKeyIsLeftToNoConnection(t *testing.T) {
	wide := modelKey("ann")
	for name, narrow := range map[string]func(*secret.LLM){
		"fewer models": func(l *secret.LLM) { l.AllowedModels = []string{"other"} },
	} {
		t.Run(name, func(t *testing.T) {
			p := newPC(t, soon)
			before := p.kept(0)
			before.up()
			before.serves(wide)
			bot := p.open("ann")
			_, err := bot.asks(wide)
			require.NoError(t, err)
			before.end()
			require.NoError(t, before.Leave())
			next := p.kept(1)
			next.up()
			next.serves(wide)
			_, err = bot.asks(wide)
			require.NoError(t, err, "control: it grants the same")

			key, llm := wide, *wide.LLM
			narrow(&llm)
			key.LLM = &llm
			next.serves(key)
			_, err = bot.asks(wide)
			assert.Error(t, err)
		})
	}
}

// A gateway that an app before ADR-0444 filled holds the owner's limits
// itself, and its bots go on through it.
func TestKeeper_AGatewayOfBeforeThatHoldsALimitIsLeftToItsConnections(t *testing.T) {
	p := newPC(t, soon)
	key := modelKey("ann")
	before := p.kept(0)
	before.up()
	before.serves(key)
	bot := p.open("ann")
	_, err := bot.asks(key)
	require.NoError(t, err)
	before.end()
	require.NoError(t, before.Leave())
	file := filepath.Join(before.Dir(), "granted")
	raw, err := os.ReadFile(file) //nolint:gosec // the test's folder
	require.NoError(t, err)
	none := " limits anthropic 0 0"
	require.Contains(t, string(raw), none, "an app of before reads that this gateway holds no limit")
	require.NoError(t, os.WriteFile(file, []byte(strings.ReplaceAll(string(raw), none, " limits anthropic 60 1000")), 0o600))

	next := p.kept(1)
	next.up()
	next.serves(key)
	_, err = bot.asks(key)
	require.NoError(t, err)
	assert.Equal(t, 2, p.running())

	key.SpentUntil = tomorrow
	next.serves(key)
	_, err = bot.asks(key)
	require.Error(t, err, "a key that is spent for the day is left to no connection")
}

// An app of a release without a keeper listens for tokens at the path
// where the keeper did.
func TestKeeper_ThatEndsLeavesTheSocketOfTheAppThatListensNow(t *testing.T) {
	p := newPC(t, soon)
	one := p.kept(0)
	one.up()
	one.serves()
	at := egresssocket.TokenBroker(p.home)
	require.NoError(t, os.Remove(at))
	other, err := net.Listen("unix", at)
	require.NoError(t, err)
	defer func() { _ = other.Close() }()
	require.NoError(t, p.unit("", one.Dir())(t.Context(), "stop"))
	require.Eventually(t, func() bool { return p.running() == 0 }, soon, step)
	_, err = os.Lstat(at)
	assert.NoError(t, err)
}

func TestRunner_WhereASocketsPathIsTooLongForAGenerationTheGatewayIsTheApps(t *testing.T) {
	p := newPC(t, soon)
	room := 103 - len(egresssocket.Proxy("", ""))
	p.home = filepath.Join(p.home, strings.Repeat("h", room-len(p.home)-2))
	require.NoError(t, os.MkdirAll(p.home, 0o700))
	key := modelKey("ann")
	one := p.app(0, nil)
	assert.Equal(t, p.home, one.Dir())
	one.up()
	one.serves(key)
	said, err := p.open("ann").asks(key)
	require.NoError(t, err)
	assert.Contains(t, said, carried)
	assert.True(t, one.CutsWork(t.Context()))
}

func TestKeeper_EndsWhereNoAppIsThereAnyMore(t *testing.T) {
	p := newPC(t, 300*time.Millisecond)
	one := p.kept(0)
	one.up()
	time.Sleep(600 * time.Millisecond)
	assert.Equal(t, 1, p.running(), "an app is there")
	one.end()
	require.NoError(t, one.Leave())
	require.Eventually(t, func() bool { return p.running() == 0 }, soon, step)
}

func TestKeeper_ThatDiedIsStartedAgainAndGivenItsTable(t *testing.T) {
	p := newPC(t, soon)
	one := p.kept(0)
	assert.False(t, one.up())
	require.NoError(t, p.unit("", one.Dir())(t.Context(), "stop"))
	assert.True(t, one.up(), "its table was in its memory")
}

func TestKeeper_HoldsAQuestionForATokenUntilAnAppAnswers(t *testing.T) {
	p := newPC(t, soon)
	one := p.kept(0)
	one.up()
	asked, err := net.Dial("unix", egresssocket.TokenBroker(one.Dir()))
	require.NoError(t, err)
	defer func() { _ = asked.Close() }()
	_, err = io.WriteString(asked, "which token?")
	require.NoError(t, err)
	time.Sleep(200 * time.Millisecond)

	broker, err := net.Listen("unix", one.TokenBroker())
	require.NoError(t, err)
	defer func() { _ = broker.Close() }()
	require.NoError(t, broker.(*net.UnixListener).SetDeadline(time.Now().Add(soon)))
	var got net.Conn
	for question := make([]byte, len("which token?")); string(question) != "which token?"; {
		if got != nil {
			_ = got.Close() // the gateway's own, which it keeps open
		}
		got, err = broker.Accept()
		require.NoError(t, err)
		require.NoError(t, got.SetReadDeadline(time.Now().Add(soon)))
		_, err = io.ReadFull(got, question)
		require.NoError(t, err)
	}
	_, err = io.WriteString(got, "this one")
	require.NoError(t, err)
	require.NoError(t, got.Close())
	answer, err := io.ReadAll(asked)
	require.NoError(t, err)
	assert.Equal(t, "this one", string(answer))
}

func TestRunner_WhereNoKeeperStartsTheGatewayEndsWithTheApp(t *testing.T) {
	p := newPC(t, soon)
	key := modelKey("ann")
	for name, unit := range map[string]func(context.Context, string) error{
		"no launcher": nil,
		"no unit": func(_ context.Context, verb string) error {
			if verb == "start" {
				return errors.New("Unit garam-egress@.service not found")
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			one := p.app(0, unit)
			one.up()
			one.serves()
			assert.False(t, one.CutsWork(t.Context()), "no bot's work goes through it")
			one.serves(key)
			assert.True(t, one.CutsWork(t.Context()))
			assert.Equal(t, egresssocket.TokenBroker(one.Dir()), one.TokenBroker())
			said, err := p.open("ann").asks(key)
			require.NoError(t, err)
			assert.Contains(t, said, carried)
			one.end()
			require.NoError(t, one.End())
			_, err = net.Dial("unix", egresssocket.LLM(p.home, "ann"))
			assert.Error(t, err)
		})
	}
}

func TestNewKeeper_RunsNoProgramOfAnotherGeneration(t *testing.T) {
	p := newPC(t, soon)
	r, err := egress.NewRunner(p.programs[0], p.home, "1.0.0", false, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	_, err = egress.NewKeeper(p.programs[1], r.Dir(), slog.New(slog.DiscardHandler))
	assert.Error(t, err)
}

// An address the owner takes back is left to no connection of before,
// and one that is confirmed still costs none.
func TestKeeper_AnAddressThatIsConfirmedNoMoreIsLeftToNoConnection(t *testing.T) {
	key := modelKey("ann")
	at := addresses("10.9.0.5")
	var unread error
	begin := func(t *testing.T, release int) (now *app, bot *open) {
		t.Helper()
		at, unread = addresses("10.9.0.5"), nil
		p := newPC(t, soon)
		before := p.kept(0)
		before.up()
		setAll(t, egress.New(before.Dir(), owner(&at, &unread)), []secret.Copy{key})
		require.NoError(t, before.Synced(true))
		bot = p.open("ann")
		_, err := bot.asks(key)
		require.NoError(t, err)
		before.end()
		require.NoError(t, before.Leave())
		now = p.kept(release)
		now.up()
		return now, bot
	}
	goesOn := func(t *testing.T, bot *open, why string) {
		t.Helper()
		said, err := bot.asks(key)
		require.NoError(t, err, why)
		assert.Contains(t, said, carried, why)
	}
	t.Run("another release of the gateway", func(t *testing.T) {
		now, bot := begin(t, 1)
		g := egress.New(now.Dir(), owner(&at, &unread))
		setAll(t, g, []secret.Copy{key})
		require.NoError(t, now.Synced(true))
		goesOn(t, bot, "the same address")
		at = addresses("10.9.0.5", "10.9.0.6")
		require.NoError(t, g.Again(t.Context()))
		goesOn(t, bot, "one more")
		unread = errors.New("not read")
		require.NoError(t, g.Again(t.Context()))
		goesOn(t, bot, "one that could not be read")
		at, unread = addresses("10.9.0.6"), nil
		require.NoError(t, g.Again(t.Context()))
		_, err := bot.asks(key)
		require.Error(t, err)
	})
	for name, release := range map[string]int{"the same gateway": 0, "another release of it": 1} {
		t.Run("by an app that gave no table, "+name, func(t *testing.T) {
			now, bot := begin(t, release)
			g := egress.New(now.Dir(), owner(&at, &unread))
			require.NoError(t, g.Again(t.Context()))
			goesOn(t, bot, "the same address")
			at = addresses("10.9.0.6")
			require.NoError(t, g.Again(t.Context()))
			now.pc.refuses(bot, key)
		})
	}
	// An update ends no connection of a bot's.
	t.Run("a gateway of a version that wrote none down", func(t *testing.T) {
		now, bot := begin(t, 1)
		held, err := filepath.Glob(filepath.Join(now.pc.home, "*", "addresses"))
		require.NoError(t, err)
		require.Len(t, held, 1)
		require.NoError(t, os.Remove(held[0]))
		at = addresses("10.9.0.6")
		setAll(t, egress.New(now.Dir(), owner(&at, &unread)), []secret.Copy{key})
		require.NoError(t, now.Synced(true))
		goesOn(t, bot, "it ends with its last connection")
	})
}

// owner is one who confirmed at of every name.
func owner(at *[]netip.Addr, unread *error) egress.Confirmed {
	return func(context.Context, string) ([]netip.Addr, error) { return *at, *unread }
}
