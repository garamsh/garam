package holder

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// The room of the PC's disk that holds the Linux's disks (ADR-0477
// decision 35).
const (
	// KeptFree is what the PC keeps free while bots work. Below it no
	// command starts, which the daemon sees to, and what was stopped
	// for want of room starts again only above it, so that it does not
	// stop and start by turns.
	KeptFree = 10 << 30
	// stopBelow has the daemon stop every bot.
	stopBelow = 5 << 30
	// endBelow ends the Linux in order, before a write of it can fail:
	// the bots are stopped and the room still goes.
	endBelow = 2 << 30
	// lookRoom is how often the free room is read.
	lookRoom = 2 * time.Second
)

// errFull is a Linux that was ended for want of room.
var errFull = errors.New("the PC's disk is almost full")

// linuxOff is what the mark holds where the Linux is off with the bots.
const linuxOff = "off"

// Stopped is what is stopped for want of room.
type Stopped int

// What is stopped, each holding what is before it.
const (
	StoppedNone Stopped = iota
	StoppedBots
	StoppedLinux
)

// StoppedAt is what the file at mark says is stopped. One that cannot
// be read says the bots.
func StoppedAt(mark string) Stopped {
	if mark == "" {
		return StoppedNone
	}
	said, err := os.ReadFile(mark) //nolint:gosec // the holder's own mark
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return StoppedNone
	case string(said) == linuxOff:
		return StoppedLinux
	}
	return StoppedBots
}

func (p *Program) mark(said string) {
	if err := replace(p.FullMark, said); err != nil {
		p.Holder.Log.Warn("it is not kept that something is stopped for want of room", "error", err)
	}
}

// replace has the file at path hold said. It is whole once it is there.
func replace(path, said string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*.full")
	if err != nil {
		return err
	}
	_, err = f.WriteString(said)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		err = errors.Join(err, os.Remove(f.Name()))
	}
	return err
}

// look keeps at FullMark what free bytes ask to be stopped, and is
// whether the Linux is to be off.
func (p *Program) look(free int64) (off bool, err error) {
	stopped := StoppedAt(p.FullMark)
	switch {
	case free > KeptFree:
		if stopped == StoppedNone {
			return false, nil
		}
		err := os.Remove(p.FullMark)
		// One that another reads just then stays for the next look.
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !busy(err) {
			return stopped == StoppedLinux, err
		}
		return err != nil && busy(err) && stopped == StoppedLinux, nil
	case stopped == StoppedLinux:
		return true, nil
	case free < endBelow:
		p.mark(linuxOff)
		return true, nil
	case free < stopBelow && stopped == StoppedNone:
		p.mark("")
	}
	return false, nil
}

// roomy returns once the PC has room for the Linux to start, or ctx
// ends.
func (p *Program) roomy(ctx context.Context) error {
	for said := false; ; {
		off := StoppedAt(p.FullMark) == StoppedLinux
		free, err := p.Room()
		if err != nil {
			p.Holder.Log.Warn("the free room of the PC's disk is not known", "error", err)
		} else if off, err = p.look(free); err != nil {
			return err
		}
		if !off {
			return nil
		}
		if !said {
			said = true
			p.Holder.Log.Warn("garam's Linux waits for room on the PC's disk", "free", free)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cmp.Or(p.lookRoom, lookRoom)):
		}
	}
}

// watchRoom looks at the room while the Linux is held, and ends the
// context it answers, with errFull as its cause, once the Linux is to
// be off.
func (p *Program) watchRoom(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for unread := false; ; {
			select {
			case <-ctx.Done():
				return
			case <-time.After(cmp.Or(p.lookRoom, lookRoom)):
			}
			free, err := p.Room()
			if err != nil {
				if !unread {
					p.Holder.Log.Warn("the free room of the PC's disk is not known", "error", err)
				}
				unread = true
				continue
			}
			unread = false
			off, err := p.look(free)
			if err != nil {
				p.Holder.Log.Warn("what was stopped for want of room is not started", "error", err)
			}
			if off {
				cancel(errFull)
				return
			}
		}
	}()
	return ctx, func() { cancel(nil); <-done }
}
