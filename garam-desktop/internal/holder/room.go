package holder

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"time"
)

// The room of the PC's disk that holds the Linux's disks (ADR-0477
// decision 35).
const (
	// KeptFree is what the PC keeps free while bots work. Below it no
	// command starts, which the daemon sees to.
	KeptFree = 10 << 30
	// stopBelow ends the Linux in order, before a write of it can fail. It
	// starts again once more than KeptFree is free, so that it does not end
	// and start by turns.
	stopBelow = 5 << 30
	// lookRoom is how often the free room is read.
	lookRoom = 2 * time.Second
)

// errFull is a Linux that was ended, or not started, for want of room.
var errFull = errors.New("the PC's disk is almost full")

// full is whether the file at FullMark says that the Linux is off for want
// of room.
func (p *Program) full() bool {
	_, err := os.Lstat(p.FullMark)
	return p.FullMark != "" && !errors.Is(err, fs.ErrNotExist)
}

func (p *Program) markFull() {
	// It is a few bytes of what the Linux no longer writes.
	if err := os.WriteFile(p.FullMark, nil, 0o600); err != nil {
		p.Holder.Log.Warn("it is not kept that garam's Linux is off for want of room", "error", err)
	}
}

// roomy returns once the PC has room for the Linux to start, or ctx ends.
// One that was ended for want of room waits for more than one that was
// not.
func (p *Program) roomy(ctx context.Context) error {
	for said := false; ; {
		free, err := p.Room()
		full := p.full()
		switch {
		case err != nil && !full:
			p.Holder.Log.Warn("the free room of the PC's disk is not known", "error", err)
			return nil
		case err == nil && (full && free > KeptFree || !full && free >= stopBelow):
			if err := os.Remove(p.FullMark); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			return nil
		}
		if !said {
			said = true
			p.Holder.Log.Warn("garam's Linux waits for room on the PC's disk", "free", free, "error", err)
		}
		if !full {
			p.markFull()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cmp.Or(p.lookRoom, lookRoom)):
		}
	}
}

// watchRoom ends the context it answers once the PC's disk is almost full,
// with errFull as its cause.
func (p *Program) watchRoom(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(cmp.Or(p.lookRoom, lookRoom)):
			}
			if free, err := p.Room(); err == nil && free < stopBelow {
				// Said before the Linux ends, which takes a while.
				p.markFull()
				cancel(errFull)
				return
			}
		}
	}()
	return ctx, func() { cancel(nil); <-done }
}
