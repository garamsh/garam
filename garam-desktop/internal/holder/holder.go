// Package holder holds garam's Linux on a PC whose own system runs no bot
// (ADR-0477): it starts the machine the Linux is in, joins the bridge to it
// for the app, and ends it in order.
package holder

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

// ErrStopped is a Linux that ended though nobody asked it to.
var ErrStopped = errors.New("garam's Linux ended by itself")

const (
	// offLimit is how long a Linux that was told to turn off has for it. Its
	// daemon has 210 seconds, for the bots' tool calls in hand and a login's
	// renewal under way (garam-bot-daemon.service), and the manager of the
	// daemon a little longer (packaging/linux-system).
	offLimit = 4 * time.Minute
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
	// Key opens the disk of the logins.
	Key *Key
	Log *slog.Logger

	// offLimit and pressAgain are those above where they are not set.
	offLimit, pressAgain time.Duration
	sleep                sleeper
}

// Run runs the Linux in m until ctx ends, and then ends it in order. It
// returns once the Linux runs no more, or could not be ended. The app is
// told that the Linux is off no sooner.
func (h *Holder) Run(ctx context.Context, m Machine) error {
	off, err := h.Folder.Runs(ctx, h.Work)
	if err != nil {
		return err
	}
	stop, err := h.follow(ctx)
	if err != nil {
		return errors.Join(err, off())
	}
	defer stop()
	if err := m.Start(ctx); err != nil {
		if gone(m) {
			err = errors.Join(err, off())
		}
		return fmt.Errorf("start garam's Linux: %w", err)
	}
	if err := h.Key.open(ctx, m); err != nil {
		// No bot is there yet, so nothing is lost by ending it at once.
		if gone(m) {
			err = errors.Join(err, off())
		}
		return fmt.Errorf("start garam's Linux: %w", err)
	}
	// What the Linux ends in order may still need the PC.
	joined, leave := context.WithCancel(context.WithoutCancel(ctx))
	left := make(chan struct{})
	go func() { defer close(left); h.join(joined, m) }()
	defer func() { leave(); <-left }()

	select {
	case <-m.Done():
		return errors.Join(ErrStopped, off())
	case <-ctx.Done():
	}
	if err := h.end(m); err != nil {
		return err
	}
	return off()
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
	}, h.sleep.woke)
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
	limit, again := cmp.Or(h.offLimit, offLimit), cmp.Or(h.pressAgain, pressAgain)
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
		return fmt.Errorf("stop garam's Linux: %w", err)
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
