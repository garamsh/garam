package holder

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

const (
	// WorkSize is the largest the disk of the work grows. It takes room on
	// the PC only as it is written.
	WorkSize = 64 << 30
	// answerWithin is how long the daemon of a system that has one to go
	// back to may take to answer, from the disk of the logins being open.
	answerWithin = 3 * time.Minute
	// startAgain is how long the second try of a start waits.
	startAgain = 2 * time.Second
)

// Systems are garam's Linux as it lies on this PC
// (update.LinuxSystems).
type Systems interface {
	System() (update.LinuxSystem, error)
	Before(update.LinuxSystem) (update.LinuxSystem, error)
	Answered(update.LinuxSystem) error
}

// Program is the holder as a program of its own.
type Program struct {
	// Holder is all but its Key, which is read from Keys.
	Holder *Holder
	// Logins is the disk of the logins.
	Logins  string
	Keys    Keys
	Systems Systems
	// Machine makes one of s, whose disks, memory and processors are those
	// of Spec and whose system is one of Systems.
	Machine func(s Spec) (Machine, error)
	Spec    Spec

	// They are those above where they are not set.
	answerWithin, startAgain time.Duration
}

// Run makes the disks where there are none and holds the newest system
// until ctx ends. One that does not start, or whose daemon does not
// answer, gives way to the one before, while that is kept (ADR-0477
// decision 10).
func (p *Program) Run(ctx context.Context) error {
	if err := MakeWork(p.Holder.Work, WorkSize); err != nil {
		return err
	}
	key, err := KeyIn(p.Keys)
	if err != nil {
		return err
	}
	p.Holder.Key = &key
	if err := p.changes(ctx, func() error { return MakeLogins(p.Logins) }); err != nil {
		return err
	}
	newest, err := p.Systems.System()
	if err != nil {
		return err
	}
	before, err := p.Systems.Before(newest)
	back := err == nil
	if err != nil && !errors.Is(err, update.ErrNoSystem) {
		p.Holder.Log.Warn("garam's Linux before this one is not one to go back to", "error", err)
	}
	if err := errors.Join(newest.Close(), before.Close()); err != nil {
		return err
	}
	answered, err := p.start(ctx, p.Systems.System, back)
	if err == nil || !back || answered || ctx.Err() != nil || errors.Is(err, bridge.ErrRuns) {
		return err
	}
	p.Holder.Log.Warn("the new system of garam's Linux did not start, and the one before is started", "error", err)
	_, err = p.start(ctx, func() (update.LinuxSystem, error) { return p.Systems.Before(newest) }, false)
	return err
}

// start holds the system that which answers, and says whether its
// daemon answered. A start that failed is tried once more: an app that
// looks whether the Linux runs has its disk locked for a moment. Where
// there is no system to go back to, a disk of the logins that the key
// does not open is put aside for a new one.
func (p *Program) start(ctx context.Context, which func() (update.LinuxSystem, error), back bool) (answered bool, err error) {
	again, anew := true, !back
	for {
		answered, err = p.once(ctx, which, back)
		switch {
		case ctx.Err() != nil || !errors.Is(err, ErrNotStarted):
			return answered, err
		case anew && errors.Is(err, ErrLogins):
			p.Holder.Log.Warn("the disk of the logins is put aside, and the person signs in again on a new one")
			if err := p.changes(ctx, p.newLogins); err != nil {
				return false, err
			}
			anew = false
		case again && !errors.Is(err, ErrLogins):
			p.Holder.Log.Warn("garam's Linux did not start, and is started once more", "error", err)
			again = false
			select {
			case <-ctx.Done():
				return false, err
			case <-time.After(cmp.Or(p.startAgain, startAgain)):
			}
		default:
			return answered, err
		}
	}
}

// once holds one machine. The system is asked for anew each time: what
// starts a machine is read from copies that a machine before has read
// to their end.
func (p *Program) once(ctx context.Context, which func() (update.LinuxSystem, error), back bool) (answered bool, err error) {
	system, err := which()
	if err != nil {
		return false, err
	}
	closed := false
	end := func() {
		if !closed {
			closed = true
			if err := system.Close(); err != nil {
				p.Holder.Log.Warn("a copy that started garam's Linux was not closed", "error", err)
			}
		}
	}
	defer end()
	spec := p.Spec
	spec.Kernel, spec.Initrd, spec.System, spec.CommandLine = system.Kernel, system.Initrd, system.System, system.CommandLine
	spec.Work, spec.Logins = p.Holder.Work, p.Logins
	m, err := p.Machine(spec)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	// Each machine has one of its own: what it knows of a sleep is of its
	// run.
	of := p.Holder
	h := &Holder{
		Folder: of.Folder, Work: of.Work, Told: of.Told, Sleeps: of.Sleeps, Key: of.Key, Log: of.Log,
		offLimit: of.offLimit, pressAgain: of.pressAgain, booted: end,
	}
	if back {
		h.within = cmp.Or(p.answerWithin, answerWithin)
	}
	h.answered = func() {
		answered = true
		if err := p.Systems.Answered(system); err != nil {
			h.Log.Warn("the system of garam's Linux before this one is kept", "error", err)
		}
	}
	err = h.Run(ctx, m)
	return answered, err
}

// changes has the Linux not run while change does to its disks.
func (p *Program) changes(ctx context.Context, change func() error) error {
	release, err := p.Holder.Folder.Runs(ctx, p.Holder.Work)
	if err != nil {
		return err
	}
	return errors.Join(change(), release())
}

// newLogins puts the disk of the logins aside, which keeps what it
// holds, and makes a new one.
func (p *Program) newLogins() error {
	ext := filepath.Ext(p.Logins)
	aside := strings.TrimSuffix(p.Logins, ext) + "-" + time.Now().UTC().Format("20060102T150405.000") + ext
	// A link takes the place of nothing.
	if err := os.Link(p.Logins, aside); err != nil {
		return fmt.Errorf("put the disk of the logins aside: %w", err)
	}
	if err := os.Remove(p.Logins); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("put the disk of the logins aside: %w", err)
	}
	return MakeLogins(p.Logins)
}
