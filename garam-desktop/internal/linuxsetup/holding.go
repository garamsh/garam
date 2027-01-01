package linuxsetup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
)

// HolderID is the bundle ID of the program that holds garam's Linux,
// which macOS knows its login item by.
const HolderID = "sh.garam.desktop.linux"

// endsWithin is how long a holder that was told to end may take: its
// Linux ends in order first, for as long as it has for that.
const endsWithin = holder.OffLimit + time.Minute

// Program is Holding by the holder's program.
type Program struct {
	Folder bridge.Folder
	// Said is the file in which a holder leaves why it ended.
	Said string
	// Open has macOS run the program, which is no child of the app.
	Open func(ctx context.Context) error
	// Is says whether the process pid is a holder. A number that a holder
	// left may be another program's by now.
	Is func(pid int) bool

	// endsWithin and abandonWithin are those below where they are not set.
	endsWithin, abandonWithin time.Duration
}

var _ Holding = (*Program)(nil)

// Ending implements Holding.
func (p *Program) Ending() bool { return p.Folder.Ending() }

// Outlast implements Holding.
func (p *Program) Outlast(ctx context.Context) error {
	within := p.endsWithin
	if within == 0 {
		within = endsWithin
	}
	late := time.After(within)
	for p.Folder.Ending() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-late:
			return errors.New("the holder of garam's Linux that was told to end did not")
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// abandonWithin bounds how long one that was opened is waited for to be
// told to end.
const abandonWithin = 5 * time.Second

// Abandon implements Holding.
func (p *Program) Abandon() {
	until := time.Now().Add(cmp.Or(p.abandonWithin, abandonWithin))
	for !p.There() {
		if p.Why() != holder.WhyNone || time.Now().After(until) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	// It is what cannot be told that stays.
	_ = p.Tell(time.Until(until))
}

// Start implements Holding. One that runs is left as it is.
func (p *Program) Start(ctx context.Context) error {
	if p.There() {
		return nil
	}
	if err := holder.Unsay(p.Said); err != nil {
		return err
	}
	return p.Open(ctx)
}

// Stop implements Holding.
func (p *Program) Stop(ctx context.Context) error {
	within := p.endsWithin
	if within == 0 {
		within = endsWithin
	}
	ctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	told := 0
	for {
		pid, there := p.Folder.Holder()
		if !there {
			return nil
		}
		// One that has just begun has not said which process it is.
		if pid != 0 && pid != told && p.Is(pid) {
			if err := p.end(pid); err != nil {
				return err
			}
			told = pid
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the holder of garam's Linux did not end: %w", ctx.Err())
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Tell tells the one that runs to end and does not wait for it: it ends
// its Linux in order by itself. One that has not said which process it is
// is waited for that long to say so.
func (p *Program) Tell(within time.Duration) error {
	until := time.Now().Add(within)
	for {
		pid, there := p.Folder.Holder()
		if !there {
			return nil
		}
		if pid != 0 && p.Is(pid) {
			return p.end(pid)
		}
		if time.Now().After(until) {
			return errors.New("the holder of garam's Linux did not say which process it is")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// end tells the process pid to end, and marks first that it was told.
func (p *Program) end(pid int) error {
	if err := p.Folder.Ends(pid); err != nil {
		return fmt.Errorf("end the holder of garam's Linux: %w", err)
	}
	process, err := os.FindProcess(pid)
	if err == nil {
		err = process.Signal(syscall.SIGTERM)
	}
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("end the holder of garam's Linux: %w", err)
	}
	return nil
}

// There implements Holding.
func (p *Program) There() bool {
	_, there := p.Folder.Holder()
	return there
}

// Answers implements Holding.
func (p *Program) Answers(ctx context.Context) bool { return holder.Answers(ctx, p.Folder) }

// Why implements Holding.
func (p *Program) Why() holder.Why { return holder.Said(p.Said) }
