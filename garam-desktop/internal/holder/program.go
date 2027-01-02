package holder

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

const (
	// WorkSize is the largest the disk of the work grows. It takes room on
	// the PC only as it is written.
	WorkSize = 64 << 30
	// answerWithin is how long the daemon of a system that has one to go
	// back to may take to answer, from the disk of the logins being open,
	// on a disk of the work that a daemon answered from before.
	answerWithin = 3 * time.Minute
	// startAgain is how long the second try of a start waits, and the next
	// try to keep that a system answered.
	startAgain = 2 * time.Second
)

// Systems are garam's Linux as it lies on this PC
// (update.LinuxSystems).
type Systems interface {
	System() (update.LinuxSystem, error)
	Before(update.LinuxSystem) (update.LinuxSystem, error)
	Answered(update.LinuxSystem) error
	Failed(update.LinuxSystem) error
	Runs(update.LinuxSystem) (release func(), err error)
}

// Programs are the images of garam's programs as they lie on this PC
// (update.LinuxPrograms).
type Programs interface {
	Image(system string) (update.LinuxImage, error)
	Before(update.LinuxImage) (update.LinuxImage, error)
	Answered(update.LinuxImage) error
	Failed(got update.LinuxImage, system string) error
	Runs(update.LinuxImage) (release func(), err error)
}

// Program is the holder as a program of its own.
type Program struct {
	// Holder is all but its Key, which is read from Keys.
	Holder *Holder
	// Logins is the disk of the logins.
	Logins   string
	Keys     Keys
	Systems  Systems
	Programs Programs
	// OlderMark is the file that says that the programs that run are from
	// before the app's (folders.Linux).
	OlderMark string
	// Machine makes one of s, whose disks, memory and processors are those
	// of Spec and whose system is one of Systems.
	Machine func(s Spec) (Machine, error)
	Spec    Spec
	// Said is the end of what the machines wrote at their console.
	Said func() string
	// Began is called once this is the one holder, where it is set.
	Began func() error
	// Room is the bytes that are free where the disks are. nil watches
	// none, and FullMark is then not used.
	Room func() (int64, error)
	// FullMark is the file that says what is stopped for want of room
	// (StoppedAt).
	FullMark string

	// They are those above where they are not set.
	answerWithin, startAgain, lookRoom time.Duration
}

// Run makes the disks where there are none and holds the newest system,
// with the app's programs, until ctx ends. Where the daemon does not
// answer, or the Linux does not start, the programs or the system give
// way to those before, while they are kept (ADR-0477 decision 10,
// ADR-0501 decision 4). As the PC's disk fills it marks the bots to be
// stopped, and then ends the Linux and waits for room. It is
// bridge.ErrRuns where another holds the Linux.
func (p *Program) Run(ctx context.Context) (err error) {
	release, err := p.Holder.Folder.Alone(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	// An app that opens while the Linux ends in order waits for this one.
	stop := context.AfterFunc(ctx, func() {
		if err := p.Holder.Folder.Ends(os.Getpid()); err != nil {
			p.Holder.Log.Warn("it is not said that the holder of garam's Linux ends", "error", err)
		}
	})
	defer stop()
	if p.Began != nil {
		if err := p.Began(); err != nil {
			return err
		}
	}
	// What a holder before this one ran says nothing of this one.
	if err := os.Remove(p.OlderMark); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// A new disk of the work has no daemon yet.
	if _, err := os.Lstat(p.Holder.Work); errors.Is(err, fs.ErrNotExist) {
		if err := os.Remove(p.daemonMark()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := MakeWork(p.Holder.Work, WorkSize); err != nil {
		return err
	}
	key, err := p.key()
	if err != nil {
		return err
	}
	p.Holder.Key = &key
	if err := p.changes(ctx, func() error { return MakeLogins(p.Logins) }); err != nil {
		return err
	}
	if p.Room == nil {
		return p.held(ctx)
	}
	for {
		if err := p.roomy(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		watched, stop := p.watchRoom(ctx)
		err := p.held(watched)
		stop()
		if ctx.Err() != nil || !errors.Is(context.Cause(watched), errFull) || errors.Is(err, ErrNotStopped) {
			return err
		}
		p.Holder.Log.Warn("garam's Linux was ended, as the PC's disk is almost full", "error", err)
	}
}

// held holds the newest system with the app's programs, or what is kept
// from before them, until ctx ends.
func (p *Program) held(ctx context.Context) error {
	newest, err := p.Systems.System()
	if err != nil {
		return err
	}
	programs, err := p.Programs.Image(newest.Snapshot)
	if err != nil {
		return errors.Join(err, newest.Close())
	}
	before, err := p.Systems.Before(newest)
	systemBefore := err == nil
	// With nothing to go back to, a new disk of the logins may be made. A
	// read that failed for a moment does not say that there is nothing.
	only := errors.Is(err, update.ErrNoSystem) || errors.Is(err, update.ErrTooOld)
	if err != nil && !errors.Is(err, update.ErrNoSystem) {
		p.Holder.Log.Warn("garam's Linux before this one is not one to go back to", "error", err)
	}
	if err := errors.Join(newest.Close(), before.Close()); err != nil {
		return err
	}
	old, err := p.Programs.Before(programs)
	programsBefore := err == nil
	if err != nil && !errors.Is(err, update.ErrNoPrograms) {
		p.Holder.Log.Warn("garam's programs before these are not ones to go back to", "error", err)
		only = false
	}

	system := p.Systems.System
	older := func() (update.LinuxSystem, error) { return p.Systems.Before(newest) }
	// What is tried, in the order in which less is given up.
	// The other image to try: the one before, or the app's own that once
	// did not start, where the one gone back to does not answer either.
	other, gaveUp := old, &programs
	if !programsBefore && programs.Own != nil {
		other, gaveUp, programsBefore = *programs.Own, nil, true
	}
	tries := []try{{system: system, programs: programs}}
	if programsBefore {
		tries = append(tries, try{system: system, programs: other, failedPrograms: gaveUp})
	}
	if systemBefore {
		tries = append(tries, try{system: older, older: true, programs: programs, failed: &newest})
		if programsBefore {
			tries = append(tries, try{system: older, older: true, programs: other, failed: &newest, failedPrograms: gaveUp})
		}
	}
	var tried *try
	for i := range tries {
		how := tries[i]
		// The disk of the logins is opened by the system: other programs
		// beside the same one open it no better.
		if errors.Is(err, ErrLogins) && tried.older == how.older {
			continue
		}
		tried = &tries[i]
		how.back = i < len(tries)-1
		// A disk of the logins is put aside only by the last system to try,
		// and only once there is no other that may open it.
		how.replace = how.older == systemBefore && (systemBefore || only)
		var answered bool
		answered, err = p.start(ctx, how)
		if err == nil || !how.back || answered || ctx.Err() != nil || errors.Is(err, bridge.ErrRuns) || errors.Is(err, ErrNotStopped) {
			return err
		}
		p.Holder.Log.Warn("garam's Linux did not start, and what is kept from before is started", "error", err, "console", p.said())
	}
	return err
}

// try is how a system is started, and with which programs.
type try struct {
	system func() (update.LinuxSystem, error)
	// older says that system is the one before.
	older    bool
	programs update.LinuxImage
	// back has a daemon that does not answer end the Linux, for another
	// try.
	back bool
	// replace has a disk of the logins that the key does not open put
	// aside for a new one.
	replace bool
	// failed and failedPrograms are what was gone back from.
	failed         *update.LinuxSystem
	failedPrograms *update.LinuxImage
}

func (p *Program) said() string {
	if p.Said == nil {
		return ""
	}
	return p.Said()
}

// daemonMark is the file beside the disk of the work that says that a
// daemon answered from it.
func (p *Program) daemonMark() string { return p.Holder.Work + ".answered" }

// start holds the system of how, and says whether its daemon answered.
// A start that failed is tried once more: an app that looks whether the
// Linux runs has its disk locked for a moment.
func (p *Program) start(ctx context.Context, how try) (answered bool, err error) {
	again, anew := true, how.replace
	// A system that once did not start may be what cannot read the disk of
	// the logins, and has none put aside.
	suspect := false
	asked := func() (update.LinuxSystem, error) {
		got, err := how.system()
		suspect = got.DidNotStart
		return got, err
	}
	for {
		answered, err = p.once(ctx, asked, how)
		switch {
		case ctx.Err() != nil || !errors.Is(err, ErrNotStarted):
			return answered, err
		case anew && !suspect && errors.Is(err, ErrLogins):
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
func (p *Program) once(ctx context.Context, which func() (update.LinuxSystem, error), how try) (answered bool, err error) {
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
	if system.Passed != nil {
		p.Holder.Log.Warn("a newer system of garam's Linux is passed over", "error", system.Passed)
	}
	// The one that runs is not removed as a newer one is brought.
	leave, err := p.Systems.Runs(system)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	defer leave()
	programs := how.programs
	if programs.Passed != nil {
		p.Holder.Log.Warn("the app's own programs of garam's Linux are passed over", "error", programs.Passed)
	}
	leavePrograms, err := p.Programs.Runs(programs)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrNotStarted, err)
	}
	defer leavePrograms()
	spec := p.Spec
	spec.Kernel, spec.Initrd, spec.System, spec.CommandLine = system.Kernel, system.Initrd, system.System, system.CommandLine
	// After what the signed command line says: of a word said twice, the
	// last holds.
	spec.Programs, spec.CommandLine = programs.Path, system.CommandLine+" "+programs.Words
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
		offLimit: of.offLimit, pressAgain: of.pressAgain,
	}
	h.booted = func() {
		end()
		if err := p.keepPrint(*of.Key); err != nil {
			h.Log.Warn("it is not kept which key opens the disk of the logins", "error", err)
		}
	}
	// A first daemon is installed in the Linux, which takes as long as it
	// does, and says nothing of the system.
	if _, err := os.Stat(p.daemonMark()); how.back && err == nil {
		h.within = cmp.Or(p.answerWithin, answerWithin)
	} else if how.failed != nil || how.failedPrograms != nil || system.Passed != nil || programs.Passed != nil {
		h.within, h.patient = cmp.Or(p.answerWithin, answerWithin), true
	}
	keeping, stop := context.WithCancel(ctx)
	var kept sync.WaitGroup
	defer func() { stop(); kept.Wait() }()
	h.answered = func() {
		answered = true
		if err := os.WriteFile(p.daemonMark(), nil, 0o600); err != nil {
			h.Log.Warn("it is not kept that a daemon of garam's Linux answered", "error", err)
		}
		// The app says that what runs is from before it.
		if how.failedPrograms != nil || programs.Passed != nil {
			if err := os.WriteFile(p.OlderMark, nil, 0o600); err != nil {
				h.Log.Warn("it is not kept that older programs of garam's Linux run", "error", err)
			}
		}
		if how.failed != nil {
			if err := p.Systems.Failed(*how.failed); err != nil {
				h.Log.Warn("the system of garam's Linux that did not start is tried again", "error", err)
			}
		}
		if how.failedPrograms != nil {
			if err := p.Programs.Failed(*how.failedPrograms, system.Snapshot); err != nil {
				h.Log.Warn("the programs of garam's Linux that did not start are tried again", "error", err)
			}
		}
		kept.Go(func() { p.keeps(keeping, system, programs) })
	}
	err = h.Run(ctx, m)
	return answered, err
}

// keeps has it kept that got answered with programs, which another that
// brings either holds up, until ctx ends.
func (p *Program) keeps(ctx context.Context, got update.LinuxSystem, programs update.LinuxImage) {
	for said := false; ; said = true {
		err := errors.Join(p.Systems.Answered(got), p.Programs.Answered(programs))
		if err == nil {
			return
		}
		if !said {
			p.Holder.Log.Warn("what is before this system and these programs of garam's Linux is kept for now", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cmp.Or(p.startAgain, startAgain)):
		}
	}
}

// changes has the Linux not run while change does to its disks.
func (p *Program) changes(ctx context.Context, change func() error) error {
	release, err := p.Holder.Folder.Runs(ctx, p.Holder.Work)
	if err != nil {
		return err
	}
	return errors.Join(change(), release())
}

// ErrOtherKey is a disk of the logins that was opened by another key than
// the one this program reads, as of a build that another team signed,
// which reads a keychain group of its own. The disk is left as it is. The
// person who removes it signs in again on a new one.
var ErrOtherKey = errors.New("the disk of the logins is of another key")

// printMark is the file beside the disk of the logins that holds the
// fingerprint of the key that opened it: the version of this form on the
// first line, and the fingerprint on the second.
func (p *Program) printMark() string { return p.Logins + ".fingerprint" }

// printForm is the first line of a printMark.
const printForm = "1"

// printIn is the fingerprint that the file at path holds, and false where
// it holds none that this program reads.
func printIn(path string) ([]byte, bool, error) {
	f, err := os.Open(path) //nolint:gosec // beside the disk of the logins
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	content, err := io.ReadAll(io.LimitReader(f, 256))
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, false, err
	}
	form, print, _ := strings.Cut(string(content), "\n")
	print = strings.TrimSuffix(print, "\n")
	if sum, err := hex.DecodeString(print); form != printForm || err != nil || len(sum) != sha256.Size {
		return nil, false, nil
	}
	return []byte(print), true, nil
}

// fingerprint tells one key from another and gives nothing of either.
func fingerprint(k Key) []byte {
	sum := sha256.Sum256(append([]byte("garam-logins key\n"), k.Bytes()...))
	return hex.AppendEncode(nil, sum[:])
}

// key is the key of the logins. Where a disk was opened before it is that
// disk's or none, and none is made: a disk without a fingerprint that a
// Linux has formatted was opened too.
func (p *Program) key() (Key, error) {
	opened := true
	// What was kept of a disk that is gone says nothing of the next.
	if _, err := os.Lstat(p.Logins); errors.Is(err, fs.ErrNotExist) {
		if err := p.forgetPrint(); err != nil {
			return Key{}, err
		}
		opened = false
	} else if making, err := unformatted(p.Logins); err != nil {
		return Key{}, err
	} else if making {
		opened = false
	}
	had, printed, err := printIn(p.printMark())
	if err != nil {
		return Key{}, fmt.Errorf("read the fingerprint of the key of the logins: %w", err)
	}
	if !printed && !opened {
		return KeyIn(p.Keys)
	}
	kept, err := p.Keys.Read()
	if errors.Is(err, ErrNoKey) {
		return Key{}, fmt.Errorf("%w: %w", ErrOtherKey, err)
	}
	if err != nil {
		return Key{}, fmt.Errorf("read the key of the logins: %w", err)
	}
	key, err := KeyOf(kept)
	if err == nil && printed && !bytes.Equal(had, fingerprint(key)) {
		err = ErrOtherKey
	}
	return key, err
}

// keepPrint has the fingerprint of k, which opened the disk of the
// logins, beside that disk. It is whole once it is there.
func (p *Program) keepPrint(k Key) (err error) {
	want := fingerprint(k)
	if had, printed, err := printIn(p.printMark()); err == nil && printed && bytes.Equal(had, want) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(p.Logins), ".new-*.fingerprint")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s\n%s\n", printForm, want)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), p.printMark())
	}
	if err != nil {
		err = errors.Join(err, os.Remove(f.Name()))
	}
	return err
}

func (p *Program) forgetPrint() error {
	if err := os.Remove(p.printMark()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// newLogins puts the disk of the logins aside, which keeps what it
// holds, and makes a new one.
func (p *Program) newLogins() error {
	aside := filepath.Join(filepath.Dir(p.Logins), asideName(p.Logins, time.Now()))
	// A link takes the place of nothing.
	if err := os.Link(p.Logins, aside); err != nil {
		return fmt.Errorf("put the disk of the logins aside: %w", err)
	}
	if err := os.Remove(p.Logins); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("put the disk of the logins aside: %w", err)
	}
	if err := p.forgetPrint(); err != nil {
		return err
	}
	return MakeLogins(p.Logins)
}
