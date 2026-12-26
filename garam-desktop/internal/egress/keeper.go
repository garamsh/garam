package egress

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

// The words an app says to a keeper, one JSON object a line. The keeper
// answers a line at each start of the gateway and none to a word. They
// are the same in every number of the protocol, since an app says the
// last two to the keepers of other generations too.
const (
	// wordHold has the keeper go on for this app.
	wordHold = "hold"
	// wordDrain has it end once no bot has a connection to it.
	wordDrain = "drain"
	// wordEnd has it end now.
	wordEnd = "end"
)

type word struct {
	Do string `json:"do"`
}

// started is what a keeper says: how often the gateway started so far.
// Each start holds no table until an app sets it.
type started struct {
	Starts int `json:"starts"`
}

// How long a keeper waits. They are variables for the tests.
var (
	// lease is how long it goes on with no app: the one that ended may
	// have been replaced, or have failed.
	lease = 2 * time.Minute
	// brokerWait is how long a question for a token waits for the app
	// that answers it: longer than an app takes to be replaced.
	brokerWait = time.Minute
	// drainLook is how often it looks whether its last connection ended.
	drainLook = 2 * time.Second
)

// KeeperCommand is the argument of the app's program that runs a
// keeper.
const KeeperCommand = "egress-keeper"

// Keeper runs one generation of the gateway for the apps that come and
// go: `garam-desktop egress-keeper` in the unit garam-egress@.service
// (ADR-0395 decision 8). It ends as an app says so, or once none was
// there for as long as its lease.
type Keeper struct {
	process *Process
	log     *slog.Logger
	// program stays open for as long as the keeper runs.
	program *os.File

	mu sync.Mutex
	// apps are the connections of the apps.
	apps   map[net.Conn]struct{}
	starts int
	// alone runs while no app is there.
	alone    *time.Timer
	draining bool
	end      context.CancelFunc
}

// NewKeeper returns the Keeper of the generation in dir, whose program
// is binary. A program that is not of that generation is refused.
func NewKeeper(binary, dir string, log *slog.Logger) (keeper *Keeper, err error) {
	program, err := os.Open(binary) //nolint:gosec // the one beside the keeper's own
	if err != nil {
		return nil, errorOf("open the gateway's program", err)
	}
	defer func() {
		if err != nil {
			_ = program.Close()
		}
	}()
	name, err := GenerationOf(program)
	if err != nil {
		return nil, errorOf("read the gateway's program", err)
	}
	if name != filepath.Base(dir) {
		return nil, fmt.Errorf("the gateway's program is of the generation %s and not of %s", name, filepath.Base(dir))
	}
	// The file that was read is the one that runs at each start: a
	// package puts another at its path meanwhile.
	opened := fmt.Sprintf("/proc/self/fd/%d", program.Fd())
	return &Keeper{process: NewProcess(opened, filepath.Dir(dir), dir, log), log: log, program: program, apps: map[net.Conn]struct{}{}}, nil
}

// Run keeps the gateway until ctx ends, an app says so or none is
// there.
func (k *Keeper) Run(ctx context.Context) error {
	defer func() { _ = k.program.Close() }()
	ctx, k.end = context.WithCancel(ctx)
	defer k.end()
	home, dir := k.process.home, k.process.dir
	if err := makeFolders(home, dir); err != nil {
		return err
	}
	apps, err := listen(ctx, filepath.Join(dir, keeperSocket))
	if err != nil {
		return err
	}
	tokens, err := listen(ctx, egresssocket.TokenBroker(dir))
	if err != nil {
		return errors.Join(err, apps.Close())
	}
	context.AfterFunc(ctx, func() { _, _ = apps.Close(), tokens.Close() })
	k.alone = time.AfterFunc(lease, func() {
		k.log.Info("no app is there any more")
		k.end()
	})
	// An app learns that the gateway ended by its connection's end.
	ended, over := context.WithCancel(context.Background())
	defer over()
	go accept(apps, func(c net.Conn) { k.serve(ended, c) })
	go accept(tokens, func(c net.Conn) { relay(ctx, c, appBroker(home)) })
	go k.drain(ctx)
	k.process.Keep(ctx, func(context.Context, bool) { k.up() })
	if current(home) != dir {
		return os.RemoveAll(dir)
	}
	return nil
}

func (k *Keeper) up() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.starts++
	for app := range k.apps {
		k.say(app)
	}
}

// say tells one app of the starts. One that does not read it is closed.
func (k *Keeper) say(app net.Conn) {
	raw, _ := json.Marshal(started{Starts: k.starts})
	_ = app.SetWriteDeadline(time.Now().Add(time.Second))
	if _, err := app.Write(append(raw, '\n')); err != nil {
		_ = app.Close()
	}
}

// serve takes the words of one app until it goes, or the gateway ended.
func (k *Keeper) serve(ended context.Context, app net.Conn) {
	stop := context.AfterFunc(ended, func() { _ = app.Close() })
	defer stop()
	k.mu.Lock()
	k.apps[app] = struct{}{}
	k.alone.Stop()
	if k.starts > 0 {
		k.say(app)
	}
	k.mu.Unlock()
	defer func() {
		_ = app.Close()
		k.mu.Lock()
		defer k.mu.Unlock()
		if delete(k.apps, app); len(k.apps) == 0 && ended.Err() == nil {
			k.alone.Reset(lease)
		}
	}()
	words := json.NewDecoder(app)
	for {
		var w word
		if err := words.Decode(&w); err != nil {
			return
		}
		switch w.Do {
		case wordEnd:
			k.end()
		case wordHold, wordDrain:
			k.mu.Lock()
			k.draining = w.Do == wordDrain
			k.mu.Unlock()
		}
	}
}

// drain ends the keeper once an app asked for it and no connection is
// left, twice in a row: a bot may be between two.
func (k *Keeper) drain(ctx context.Context) {
	none := 0
	for tick := time.Tick(drainLook); ; {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
		k.mu.Lock()
		draining := k.draining
		k.mu.Unlock()
		if open, err := connections(k.process.dir); !draining || err != nil || open > 0 {
			none = 0
		} else if none++; none == 2 {
			k.log.Info("the last connection ended")
			k.end()
			return
		}
	}
}

// connected is the state of a connected socket in /proc/net/unix
// (linux/net.h, SS_CONNECTED).
const connected = "03"

// connections counts the bots' connections to the sockets in dir. The
// kernel names the gateway's end of each by the path it listens on.
func connections(dir string) (int, error) {
	f, err := os.Open("/proc/net/unix")
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	n := 0
	for lines := bufio.NewScanner(f); lines.Scan(); {
		fields := strings.Fields(lines.Text())
		if len(fields) < 8 || fields[5] != connected {
			continue
		}
		path := strings.Join(fields[7:], " ")
		if ext := filepath.Ext(path); filepath.Dir(path) == egresssocket.Sockets(dir) && (ext == ".proxy" || ext == ".llm") {
			n++
		}
	}
	return n, nil
}

// appBroker is the socket the app answers the gateway's questions for a
// token on, whichever generation's keeper passes them on.
func appBroker(home string) string { return filepath.Join(home, "app-broker") }

// relay passes a connection of the gateway's on to the app's socket at
// path, and holds it until an app is there.
func relay(ctx context.Context, from net.Conn, path string) {
	defer func() { _ = from.Close() }()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	context.AfterFunc(ctx, func() { _ = from.Close() })
	until := time.Now().Add(brokerWait)
	var d net.Dialer
	to, err := d.DialContext(ctx, "unix", path)
	for err != nil {
		if time.Now().After(until) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
		to, err = d.DialContext(ctx, "unix", path)
	}
	defer func() { _ = to.Close() }()
	go func() {
		defer cancel()
		_, _ = io.Copy(to, from)
	}()
	_, _ = io.Copy(from, to)
}

// listen listens on the unix socket at path in place of one left there.
func listen(ctx context.Context, path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, errorOf("remove an old socket of the gateway's", err)
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		return nil, errorOf("listen for the gateway", err)
	}
	// By the time this ends, the path may be the socket of another app's:
	// one of a release without a keeper listens at the same.
	if u, ok := l.(*net.UnixListener); ok {
		u.SetUnlinkOnClose(false)
	}
	// Its folder is the owner's alone from before.
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, errors.Join(errorOf("narrow a socket of the gateway's", err), l.Close())
	}
	return l, nil
}

func accept(l net.Listener, serve func(net.Conn)) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go serve(c)
	}
}

// endWait is how long a gateway has to end.
const endWait = 10 * time.Second

// end has the keeper of the generation dir end now, and returns once
// its gateway did.
func end(dir string) error {
	app, err := dialKeeper(dir)
	if gone(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = app.Close() }()
	if err := sayWord(app, wordEnd); err != nil {
		return err
	}
	_ = app.SetReadDeadline(time.Now().Add(endWait))
	if _, err := io.Copy(io.Discard, app); errors.Is(err, os.ErrDeadlineExceeded) {
		return err
	}
	return nil
}

func dialKeeper(dir string) (net.Conn, error) {
	return net.DialTimeout("unix", filepath.Join(dir, keeperSocket), time.Second)
}

func sayWord(app net.Conn, do string) error {
	_ = app.SetWriteDeadline(time.Now().Add(time.Second))
	return json.NewEncoder(app).Encode(word{Do: do})
}

// gone says whether a failure to reach a keeper means that none runs.
func gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}
