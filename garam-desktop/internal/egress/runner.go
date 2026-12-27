package egress

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

// Runner has the gateway run for the app: under a keeper, which goes on
// while the app is replaced, or, where there is none, as the app's own
// process, which ends with it.
type Runner struct {
	binary, home, dir string
	log               *slog.Logger
	// unit does a verb of systemctl's to the keeper, nil where the app
	// runs the gateway itself.
	unit func(ctx context.Context, verb string) error

	mu sync.Mutex
	// kept says that the gateway runs under a keeper.
	kept bool
	// settled is closed once kept says how the gateway runs.
	settled chan struct{}
	// taken says that the bots come to this gateway.
	taken bool
	// keepers are the connections to the keepers, by their generation.
	keepers map[string]net.Conn
}

// NewRunner returns the Runner of the gateway's program binary, whose
// generations are in home. unit has the keeper's unit run it, by the
// app of version, and is only for an app that the launcher started.
func NewRunner(binary, home, version string, unit bool, log *slog.Logger) (*Runner, error) {
	program, err := os.Open(binary) //nolint:gosec // the one beside the app's own
	if err != nil {
		return nil, errorOf("open the gateway's program", err)
	}
	defer func() { _ = program.Close() }()
	name, err := GenerationOf(program)
	if err != nil {
		return nil, errorOf("read the gateway's program", err)
	}
	dir := filepath.Join(home, name)
	if !fits(dir) {
		log.Warn("the folder of the egress gateway has too long a path to keep one through an update", "folder", home)
		dir, unit = home, false
	}
	r := &Runner{binary: binary, home: home, dir: dir, log: log, keepers: map[string]net.Conn{},
		settled: make(chan struct{})}
	if unit {
		r.unit = func(ctx context.Context, verb string) error { return keeperUnit(ctx, verb, r.dir, version) }
	}
	return r, nil
}

// maxSocket is how long a path the gateway takes for a socket.
const maxSocket = 103

// fits says whether the sockets of every bot have room in dir. A bot's
// name is of one length there.
func fits(dir string) bool {
	return len(egresssocket.Proxy(dir, "")) <= maxSocket
}

func removeLink(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode()&fs.ModeSymlink == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// keeperUnit has systemd start or stop the keeper of the generation
// dir. The launcher reads there which version's program it is.
func keeperUnit(ctx context.Context, verb, dir, version string) error {
	if err := makeFolders(filepath.Dir(dir), dir); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, versionFile), []byte(version), 0o600); err != nil {
		return err
	}
	out, err := exec.CommandContext(ctx, "systemctl", "--user", verb, "garam-egress@"+filepath.Base(dir)+".service").CombinedOutput() //nolint:gosec // a name of this package's
	if err != nil {
		return fmt.Errorf("%w: %s", err, trimNewline(out))
	}
	return nil
}

// Dir is the folder of the gateway's generation, which its table names
// the sockets of and the bots' files are written to. Where no gateway
// runs it is the one of all generations, as the bots know it.
func (r *Runner) Dir() string {
	if r == nil {
		return egresssocket.DefaultDir()
	}
	return r.dir
}

// TokenBroker is the socket the app's token broker answers on, once the
// gateway runs (ADR-0346).
func (r *Runner) TokenBroker() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.kept {
		return appBroker(r.home)
	}
	return egresssocket.TokenBroker(r.dir)
}

// Keep has the gateway run until ctx ends, and calls up as
// [Process.Keep] does. A gateway under a keeper goes on then: End or
// Leave says what becomes of it.
func (r *Runner) Keep(ctx context.Context, up func(ctx context.Context, again bool)) {
	if r.unit != nil {
		err := r.unit(ctx, "start")
		if err == nil {
			err = r.hold(ctx, up)
		}
		if ctx.Err() != nil {
			return
		}
		r.log.Warn("the egress gateway ends with the app: its keeper did not start", "error", err)
		if err := r.unit(ctx, "stop"); err != nil {
			r.log.Warn("stop the keeper of the egress gateway", "error", err)
		}
	}
	// One that was left under a keeper has the sockets this one takes.
	if err := end(r.dir); err != nil {
		r.log.Warn("the keeper of the egress gateway did not end", "error", err)
	}
	r.settle(false)
	if r.dir == r.home {
		// The link of generations is none's here.
		if err := removeLink(egresssocket.Sockets(r.home)); err != nil {
			r.log.Warn("the egress gateway's folder of before stays", "error", err)
		}
	}
	NewProcess(r.binary, r.home, r.dir, r.log).Keep(ctx, up)
}

func (r *Runner) settle(kept bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept = kept
	select {
	case <-r.settled:
	default:
		close(r.settled)
	}
}

// CutsWork says whether a bot's work that goes through the gateway ends
// where the app is replaced: the gateway is the app's own process, and
// its table grants a bot something. It waits until the gateway runs.
func (r *Runner) CutsWork(ctx context.Context) bool {
	if r == nil {
		return false
	}
	select {
	case <-r.settled:
	case <-ctx.Done():
		return false
	}
	r.mu.Lock()
	kept := r.kept
	r.mu.Unlock()
	return !kept && !holdsOnly(r.dir, grantedFile, nothing)
}

// hold stays with the keeper until ctx ends, and starts it again where
// it ended by itself. It fails where none was there from the first.
func (r *Runner) hold(ctx context.Context, up func(ctx context.Context, again bool)) error {
	wait, known := restartAfter, false
	for {
		began := time.Now()
		keeper, err := r.reach(ctx)
		if err != nil && !known {
			return err
		}
		if err == nil {
			known, err = r.listens(ctx, keeper, known, up)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.log.Error("the keeper of the egress gateway is not there", "error", err)
		r.forget(r.dir)
		if time.Since(began) >= stableAfter {
			wait = restartAfter
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(wait*2, restartMax)
		if err := r.unit(ctx, "start"); err != nil && ctx.Err() == nil {
			r.log.Error("start the keeper of the egress gateway", "error", err)
		}
	}
}

// listens calls up at each start the keeper tells of, until it goes,
// and answers whether the gateway ever ran.
func (r *Runner) listens(ctx context.Context, keeper net.Conn, known bool, up func(ctx context.Context, again bool)) (bool, error) {
	r.settle(true)
	lines := json.NewDecoder(keeper)
	for heard := 0; ; {
		var s started
		if err := lines.Decode(&s); err != nil {
			return known, err
		}
		if s.Starts > heard {
			heard = s.Starts
			up(ctx, known)
			known = true
		}
	}
}

// reach connects to the keeper that was started, and answers a
// connection whose reading ends with ctx while it stays open.
func (r *Runner) reach(ctx context.Context) (net.Conn, error) {
	until := time.Now().Add(startTimeout)
	keeper, err := dialKeeper(r.dir)
	for err != nil && ctx.Err() == nil && time.Now().Before(until) {
		select {
		case <-ctx.Done():
		case <-time.After(50 * time.Millisecond):
		}
		keeper, err = dialKeeper(r.dir)
	}
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { _ = keeper.SetReadDeadline(time.Now()) })
	r.mu.Lock()
	r.keepers[r.dir] = keeper
	r.mu.Unlock()
	return keeper, sayWord(keeper, wordHold)
}

func (r *Runner) forget(dir string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if keeper := r.keepers[dir]; keeper != nil {
		_ = keeper.Close()
		delete(r.keepers, dir)
	}
}

// Synced takes the bots over once the gateway has its table, and where
// set says that it has not, only from a generation that serves nobody.
func (r *Runner) Synced(set bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken {
		return nil
	}
	if from := current(r.home); !set && from != "" && from != r.dir {
		if keeper, err := dialKeeper(from); err == nil {
			return keeper.Close()
		}
	}
	err := r.takeOver()
	r.taken = err == nil
	return err
}

// takeOver has the bots come to this gateway from now on. Those of
// other generations end as their last connection has.
func (r *Runner) takeOver() error {
	if err := makeFolders(r.home, r.dir); err != nil {
		return err
	}
	if r.dir != r.home {
		if err := useGeneration(r.home, r.dir); err != nil {
			return err
		}
	}
	var failed []error
	for _, other := range generations(r.home) {
		if other == r.dir {
			continue
		}
		keeper, err := dialKeeper(other)
		switch {
		case err == nil:
			if before := r.keepers[other]; before != nil {
				_ = before.Close()
			}
			r.keepers[other] = keeper
			failed = append(failed, sayWord(keeper, wordDrain))
		case gone(err):
			failed = append(failed, os.RemoveAll(other))
		default:
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// End ends every gateway of the person's, as the app was quit.
func (r *Runner) End() error { return r.part(wordEnd) }

// Leave leaves every gateway to the app that follows this one.
func (r *Runner) Leave() error { return r.part("") }

func (r *Runner) part(do string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var failed []error
	for dir, keeper := range r.keepers {
		if do != "" {
			if err := sayWord(keeper, do); err != nil && !closed(err) {
				failed = append(failed, err)
			}
		}
		_ = keeper.Close()
		delete(r.keepers, dir)
	}
	return errors.Join(failed...)
}

// closed says whether a keeper had ended before it was told to.
func closed(err error) bool {
	return errors.Is(err, net.ErrClosed) || errors.Is(err, fs.ErrClosed) || gone(err) || errors.Is(err, syscall.EPIPE)
}
