package holder

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// Distributions are garam's own on a Windows PC (wsl.Distributions).
type Distributions interface {
	Made(ctx context.Context) ([]string, error)
	Snapshot(name string) (string, bool)
	Import(ctx context.Context, snapshot string, system io.Reader) (string, error)
}

// Distributed is the holder of a Windows PC as a program of its own. Its
// Linux is a distribution of garam's, whose one disk has the work and the
// logins (ADR-0477 decision 42), and which updates its own packages.
type Distributed struct {
	// Holder is all of it, made WithoutLoginsDisk. Its Work is a file that
	// is made here and that nothing else holds: a distribution's own disk
	// does not say whether it runs.
	Holder        *Holder
	Distributions Distributions
	// Rootfs is the system that was brought and checked, for the
	// distribution that is not there yet, and the date it is of.
	Rootfs   func() (snapshot string, system io.ReadCloser, err error)
	Programs Programs
	// OlderMark is the file that says that the programs that run are from
	// before the app's.
	OlderMark string
	// Machine runs name with image, and keeps before beside it where that
	// has a Path.
	Machine func(name string, image, before update.LinuxImage) Machine
	// Began, Room and FullMark are as Program's.
	Began    func() error
	Room     func() (int64, error)
	FullMark string

	answerWithin, lookRoom time.Duration
}

// Run makes the distribution where there is none and holds it with the
// app's programs until ctx ends. Where the daemon does not answer, the
// programs give way to those before, while they are kept (ADR-0501
// decision 4). As the PC's disk fills it marks the bots to be stopped, and
// then ends the Linux and waits for room. It is bridge.ErrRuns where
// another holds the Linux.
func (d *Distributed) Run(ctx context.Context) (err error) {
	release, err := d.Holder.Folder.Alone(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	stop := context.AfterFunc(ctx, func() {
		if err := d.Holder.Folder.Ends(os.Getpid()); err != nil {
			d.Holder.Log.Warn("it is not said that the holder of garam's Linux ends", "error", err)
		}
	})
	defer stop()
	if d.Began != nil {
		if err := d.Began(); err != nil {
			return err
		}
	}
	if err := os.Remove(d.OlderMark); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	work, err := os.OpenFile(d.Holder.Work, os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if err := work.Close(); err != nil {
		return err
	}
	if d.Room == nil {
		return d.held(ctx)
	}
	// The room of the disk is watched as on a Mac.
	room := &Program{Holder: d.Holder, Room: d.Room, FullMark: d.FullMark, lookRoom: d.lookRoom}
	for {
		if err := room.roomy(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		watched, stop := room.watchRoom(ctx)
		err := d.held(watched)
		stop()
		if ctx.Err() != nil || !errors.Is(context.Cause(watched), errFull) || errors.Is(err, ErrNotStopped) {
			return err
		}
		d.Holder.Log.Warn("garam's Linux was ended, as the PC's disk is almost full", "error", err)
	}
}

// distribution is the one of the newest system that garam made here, which
// is made where there is none.
func (d *Distributed) distribution(ctx context.Context) (name string, err error) {
	made, err := d.Distributions.Made(ctx)
	if err != nil {
		// One that cannot be read may hold the work, so none is made beside
		// it.
		return "", err
	}
	if len(made) > 0 {
		return slices.Max(made), nil
	}
	snapshot, system, err := d.Rootfs()
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, system.Close()) }()
	return d.Distributions.Import(ctx, snapshot, system)
}

// held holds the distribution with the app's programs, or those before
// them, until ctx ends.
func (d *Distributed) held(ctx context.Context) error {
	name, err := d.distribution(ctx)
	if err != nil {
		return err
	}
	snapshot, ok := d.Distributions.Snapshot(name)
	if !ok {
		return fmt.Errorf("%q is no distribution of garam's", name)
	}
	image, err := d.Programs.Image(snapshot)
	if err != nil {
		return err
	}
	old, err := d.Programs.Before(image)
	kept := err == nil
	if err != nil && !errors.Is(err, update.ErrNoPrograms) {
		d.Holder.Log.Warn("garam's programs before these are not ones to go back to", "error", err)
	}
	if image.Passed != nil {
		d.Holder.Log.Warn("the app's own programs of garam's Linux are passed over", "error", image.Passed)
	}
	// The other to try, and what is given up where it answers.
	other, gaveUp := old, &image
	if !kept && image.Own != nil {
		other, gaveUp, kept = *image.Own, nil, true
	}
	if !kept {
		_, err := d.once(ctx, name, snapshot, image, update.LinuxImage{}, nil, false)
		return err
	}
	answered, err := d.once(ctx, name, snapshot, image, other, nil, true)
	if err == nil || answered || ctx.Err() != nil || errors.Is(err, bridge.ErrRuns) || errors.Is(err, ErrNotStopped) {
		return err
	}
	d.Holder.Log.Warn("garam's Linux did not start, and is started with the other programs", "error", err)
	_, err = d.once(ctx, name, snapshot, other, image, gaveUp, false)
	return err
}

// once holds one machine with image, and says whether its daemon answered.
// back has a daemon that does not answer end the Linux, for another try,
// and failed is what was gone back from.
func (d *Distributed) once(ctx context.Context, name, snapshot string, image, beside update.LinuxImage, failed *update.LinuxImage, back bool) (answered bool, err error) {
	leave, err := d.Programs.Runs(image)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	defer leave()
	of := d.Holder
	h := &Holder{
		Folder: of.Folder, Work: of.Work, Told: of.Told, Sleeps: of.Sleeps, Log: of.Log,
		keyless: of.keyless, offLimit: of.offLimit, pressAgain: of.pressAgain,
	}
	switch {
	case back:
		h.within = cmp.Or(d.answerWithin, answerWithin)
	case failed != nil || image.Passed != nil:
		h.within, h.patient = cmp.Or(d.answerWithin, answerWithin), true
	}
	keeping, stop := context.WithCancel(ctx)
	var kept sync.WaitGroup
	defer func() { stop(); kept.Wait() }()
	h.answered = func() {
		answered = true
		// The app says that what runs is from before it.
		if failed != nil || image.Passed != nil {
			if err := os.WriteFile(d.OlderMark, nil, 0o600); err != nil {
				h.Log.Warn("it is not kept that older programs of garam's Linux run", "error", err)
			}
		}
		if failed != nil {
			if err := d.Programs.Failed(*failed, snapshot); err != nil {
				h.Log.Warn("the programs of garam's Linux that did not start are tried again", "error", err)
			}
		}
		kept.Go(func() { d.keeps(keeping, image) })
	}
	err = h.Run(ctx, d.Machine(name, image, beside))
	return answered, err
}

// keeps has it kept that image answered, which another that brings one
// holds up, until ctx ends.
func (d *Distributed) keeps(ctx context.Context, image update.LinuxImage) {
	for said := false; ; said = true {
		err := d.Programs.Answered(image)
		if err == nil {
			return
		}
		if !said {
			d.Holder.Log.Warn("what is before these programs of garam's Linux is kept for now", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(startAgain):
		}
	}
}
