package linuxsetup

import (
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

	// endsWithin is that above where it is not set.
	endsWithin time.Duration
}

var _ Holding = (*Program)(nil)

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
			if err := end(pid); err != nil {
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
			return end(pid)
		}
		if time.Now().After(until) {
			return errors.New("the holder of garam's Linux did not say which process it is")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// end tells the process pid to end.
func end(pid int) error {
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
