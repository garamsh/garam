// Package holder holds garam's Linux on a PC whose own system runs no bot
// (ADR-0477): it starts the machine the Linux is in, joins the bridge to it
// for the app, and ends it in order.
package holder

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

var (
	// ErrStopped is a Linux that ended though nobody asked it to.
	ErrStopped = errors.New("garam's Linux ended by itself")
	// ErrNotStarted is a Linux whose machine did not start, or whose disk
	// of the logins did not open. It runs no more.
	ErrNotStarted = errors.New("start garam's Linux")
	// ErrNotStopped is a Linux that could not be ended, and may run still.
	ErrNotStopped = errors.New("stop garam's Linux")
	// errSilent is a Linux whose daemon did not answer in the time it had.
	errSilent = errors.New("the daemon of garam's Linux did not answer")
)

const (
	// OffLimit is how long a Linux that was told to turn off has for it. Its
	// daemon has 210 seconds, for the bots' tool calls in hand and a login's
	// renewal under way (garam-bot-daemon.service), and the manager of the
	// daemon a little longer (packaging/linux-system).
	OffLimit = 4 * time.Minute
	// pressAgain is how long the next press of the power button waits. A
	// Linux that has just started hears none yet.
	pressAgain = 5 * time.Second
	// stopSettles is how long a machine that would not be stopped may take
	// to say that it runs no more.
	stopSettles = time.Second
	// joinLimit is how long one try to reach the bridge may take. macOS may
	// never answer a call to a port that nobody listens at yet.
	joinLimit = time.Second
	// joinAgain is how long the next try waits. A Linux that starts takes
	// about two seconds before it answers.
	joinAgain = 200 * time.Millisecond
	// askLimit is how long one question to the daemon may take, and
	// askAnswer bounds what is read of its answer.
	askLimit  = 5 * time.Second
	askAnswer = 64 << 10
)

// Machine is what a Linux runs in. It starts once.
type Machine interface {
	Start(ctx context.Context) error
	// Connect reaches what listens at port in the Linux.
	Connect(ctx context.Context, port uint32) (net.Conn, error)
	// TurnOff asks the Linux to end in order, and does not wait for it.
	TurnOff() error
	// Stop ends the Linux at once, as a power cut does, and returns once it
	// runs no more.
	Stop() error
	// Done is closed once the Linux runs no more.
	Done() <-chan struct{}
}

// Holder is one PC's.
type Holder struct {
	// Folder is where the app finds the Linux.
	Folder bridge.Folder
	// Work is the disk of the work, which the machine has locked.
	Work string
	// Told is what the Linux is told of the PC.
	Told bridge.Told
	// Sleeps calls will before the PC sleeps, which waits for it, and woke
	// once it woke, until stop is called. nil is a PC that never sleeps.
	Sleeps func(will, woke func()) (stop func(), err error)
	// wakes sets the clock of a Linux that stood still while the PC slept,
	// before anything more is told it. Nil, the Linux sets its own.
	wakes func(context.Context) error
	// Key opens the disk of the logins.
	Key *Key
	// keyless is a Linux with no disk of logins, which a Windows PC
	// alone says of its own (holder_windows.go). Elsewhere a holder
	// without a key starts nothing.
	keyless bool
	Log     *slog.Logger

	// offLimit and pressAgain are those above where they are not set.
	offLimit, pressAgain time.Duration
	// booted is called once the disk of the logins is open, and answered
	// once the daemon answered. Where within is set, a daemon that did not
	// answer by then has the Linux ended, or, of a patient holder, is said
	// in the log.
	booted, answered func()
	within           time.Duration
	patient          bool
	sleep            sleeper
}

// Run runs the Linux in m until ctx ends, and then ends it in order. It
// returns once the Linux runs no more, or could not be ended. The app is
// told that the Linux is off no sooner.
func (h *Holder) Run(ctx context.Context, m Machine) error {
	if h.Key == nil && !h.keyless {
		return fmt.Errorf("%w: there is no key of the disk of the logins", ErrNotStarted)
	}
	off, err := h.Folder.Runs(ctx, h.Work)
	if err != nil {
		return err
	}
	stop, err := h.follow(ctx)
	if err != nil {
		return errors.Join(err, off())
	}
	defer stop()
	// failed is err of a machine that is ended before it was any use.
	failed := func(err error) error {
		if !gone(m) {
			return fmt.Errorf("%w, which did not start: %w", ErrNotStopped, err)
		}
		return fmt.Errorf("%w: %w", ErrNotStarted, errors.Join(err, off()))
	}
	if err := m.Start(ctx); err != nil {
		return failed(err)
	}
	if !h.keyless {
		if err := h.Key.open(ctx, m); err != nil {
			// No bot is there yet, so nothing is lost by ending it at
			// once.
			return failed(err)
		}
	}
	if h.booted != nil {
		h.booted()
	}
	// What the Linux ends in order may still need the PC.
	joined, leave := context.WithCancel(context.WithoutCancel(ctx))
	left := make(chan struct{})
	go func() { defer close(left); h.join(joined, m) }()
	defer func() { leave(); <-left }()

	var answers <-chan struct{}
	var late <-chan time.Time
	if h.answered != nil {
		answers = h.awaits(joined)
		if h.within > 0 {
			late = time.After(h.within)
		}
	}
	var silent error
	for waiting := true; waiting; {
		select {
		case <-m.Done():
			return errors.Join(ErrStopped, off())
		case <-answers:
			answers, late = nil, nil
			h.answered()
		case <-late:
			if h.patient {
				late = nil
				h.Log.Warn("the daemon of the system of garam's Linux that was gone back to does not answer", "after", h.within)
				continue
			}
			silent, waiting = fmt.Errorf("%w in %s", errSilent, h.within), false
		case <-ctx.Done():
			waiting = false
		}
	}
	if err := h.end(m); err != nil {
		return errors.Join(silent, err)
	}
	return errors.Join(silent, off())
}

// Answers says whether the daemon of the Linux behind folder answers.
func Answers(ctx context.Context, folder bridge.Folder) bool {
	client := daemonOf(folder)
	defer client.CloseIdleConnections()
	return asked(ctx, client)
}

// daemonOf calls the daemon of the Linux behind folder.
func daemonOf(folder bridge.Folder) *http.Client {
	return &http.Client{Timeout: askLimit, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", folder.Daemon())
		},
	}}
}

// awaits is closed once the daemon answered over the bridge, and never
// where ctx ends first.
func (h *Holder) awaits(ctx context.Context) <-chan struct{} {
	answered := make(chan struct{})
	client := daemonOf(h.Folder)
	go func() {
		for {
			if asked(ctx, client) {
				close(answered)
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(joinAgain):
			}
		}
	}()
	return answered
}

// asked says whether the daemon told which versions it serves.
func asked(ctx context.Context, client *http.Client) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://daemon"+v1alpha1.VersionsPath, nil)
	if err != nil {
		return false
	}
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	defer func() { _ = response.Body.Close() }()
	var said v1alpha1.Versions
	return response.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(response.Body, askAnswer)).Decode(&said) == nil && len(said.Versions) > 0
}

// follow has the Linux hold no addresses of the PC's while the PC sleeps.
func (h *Holder) follow(ctx context.Context) (stop func(), err error) {
	if h.Sleeps == nil {
		return func() {}, nil
	}
	// A Linux that ends in order still holds them.
	ctx = context.WithoutCancel(ctx)
	return h.Sleeps(func() {
		if err := h.sleep.sleeps(ctx); err != nil {
			h.Log.Warn("garam's Linux may hold the PC's addresses past its sleep", "error", err)
		}
	}, func() {
		// A Linux whose clock is behind takes no address of the PC's, so
		// one that is not set is reached by nothing.
		if h.wakes != nil {
			if err := h.wakes(ctx); err != nil {
				h.Log.Warn("the clock of garam's Linux is not set after the PC's sleep", "error", err)
			}
		}
		h.sleep.woke()
	})
}

// gone says whether m runs no more, and ends one that started halfway.
func gone(m Machine) bool {
	select {
	case <-m.Done():
		return true
	default:
		return stopped(m) == nil
	}
}

// stopped stops m. One that ended by itself just before refuses that, and
// says so a moment later.
func stopped(m Machine) error {
	err := m.Stop()
	if err == nil {
		return nil
	}
	select {
	case <-m.Done():
		return nil
	case <-time.After(stopSettles):
		return err
	}
}

// end turns m off, and stops it where it takes too long.
func (h *Holder) end(m Machine) error {
	limit, again := cmp.Or(h.offLimit, OffLimit), cmp.Or(h.pressAgain, pressAgain)
	late := time.After(limit)
	var last error
	for {
		if err := m.TurnOff(); err != nil {
			last = err
		}
		select {
		case <-m.Done():
			return nil
		case <-time.After(again):
			continue
		case <-late:
		}
		break
	}
	h.Log.Warn("garam's Linux did not turn off and is stopped", "after", limit, "error", last)
	if err := stopped(m); err != nil {
		return fmt.Errorf("%w: %w", ErrNotStopped, err)
	}
	return nil
}

// join has the app reach m's Linux, and that Linux know the PC, until ctx
// or m ends.
func (h *Holder) join(ctx context.Context, m Machine) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-m.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	last := ""
	for ctx.Err() == nil {
		b, err := h.reach(ctx, m)
		if err == nil {
			h.Log.Info("the bridge to garam's Linux is up")
			err = h.serve(ctx, b)
		}
		// The same failure every time says nothing more.
		if ctx.Err() == nil && err.Error() != last {
			last = err.Error()
			h.Log.Warn("the app does not reach garam's Linux yet", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(joinAgain):
		}
	}
}

func (h *Holder) reach(ctx context.Context, m Machine) (*bridge.Bridge, error) {
	trying, cancel := context.WithTimeout(ctx, joinLimit)
	defer cancel()
	c, err := m.Connect(trying, bridge.Port)
	if err != nil {
		return nil, err
	}
	// The bridge ends with the context it is joined by.
	return bridge.Join(ctx, c, bridge.PC, h.Folder.Targets(), h.Log)
}

// serve has b joined to the app until b or ctx ends, and says why it did.
func (h *Holder) serve(ctx context.Context, b *bridge.Bridge) error {
	if err := h.sleep.joined(ctx, b); err != nil {
		h.Log.Warn("garam's Linux may hold the PC's addresses past its sleep", "error", err)
	}
	told := make(chan struct{})
	go func() { defer close(told); b.Tell(ctx, h.Told) }()
	err := b.Offer(ctx, h.Folder)
	_ = b.Close()
	<-told
	if err == nil {
		err = errors.New("the bridge ended")
	}
	return err
}
