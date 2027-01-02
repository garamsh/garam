package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// lockName is the file in a Folder that is locked while the Linux may
// run.
const lockName = "linux.lock"

// holderName is the file in a Folder that a holder has locked for as long
// as it is there.
const holderName = "holder.lock"

// unendedName is the file in a Folder that is there while a Linux was
// started and has not been seen to end, for one that no disk tells of.
const unendedName = "unended"

// Unended has f say that a Linux may run, whatever holds its files, until
// ended is called, which its holder does once it has seen it end. What a
// holder that was killed left stays, until the next one ends its Linux.
func (f Folder) Unended() (ended func() error, err error) {
	file, err := f.open(unendedName, os.O_CREATE|os.O_WRONLY)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	return func() error {
		err := os.Remove(filepath.Join(string(f), unendedName))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}, nil
}

// They are variables for the tests.
var (
	// stays is how often a holder looks that its lock is still in its place.
	stays = time.Second
	// lingers is how long the machine of a holder that was killed may take to
	// be gone, which was a tenth of a second on a Mac.
	lingers = 5 * time.Second
	// another is how long a holder waits for the one before it to be gone.
	another = time.Second
)

// endingName is the file in a Folder that says which holder was told to
// end.
const endingName = "holder.ending"

// Ends keeps in f that the holder pid was told to end: it is there a while
// longer, ending its Linux.
func (f Folder) Ends(pid int) error {
	if err := Ours(string(f), 0o077); err != nil {
		return fmt.Errorf("the folder of the holder's lock: %w", err)
	}
	file, err := f.open(endingName, os.O_CREATE|os.O_WRONLY)
	if err != nil {
		return err
	}
	return errors.Join(names(file, strconv.Itoa(pid)), file.Close())
}

// Ending says whether the holder of f was told to end. One that is gone is
// not ending.
func (f Folder) Ending() bool {
	pid, there := f.Holder()
	if !there || pid == 0 {
		return false
	}
	file, err := f.open(endingName, os.O_RDONLY)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	said, err := io.ReadAll(io.LimitReader(file, 20))
	return err == nil && string(said) == strconv.Itoa(pid)
}

// ErrRuns is a Linux that runs already, whoever holds it.
var ErrRuns = errors.New("garam's Linux runs already")

// Alone has this process be the one holder of f until release is called or
// it ends. It is ErrRuns soon after where there is another, which is not
// waited for: the person may be ending it.
func (f Folder) Alone(ctx context.Context) (release func() error, err error) {
	if err := Ours(string(f), 0o077); err != nil {
		return nil, fmt.Errorf("the folder of the holder's lock: %w", err)
	}
	waiting, waited := context.WithTimeoutCause(ctx, another, ErrRuns)
	defer waited()
	file, err := f.lock(waiting, holderName)
	if err != nil {
		return nil, fmt.Errorf("lock that garam's Linux has a holder: %w", err)
	}
	// What was said of one before is not said of this one.
	if err := os.Remove(filepath.Join(string(f), endingName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("lock that garam's Linux has a holder: %w", errors.Join(err, file.Close()))
	}
	// Whoever ends the holder reads which process it is.
	if err := names(file, strconv.Itoa(os.Getpid())); err != nil {
		return nil, fmt.Errorf("lock that garam's Linux has a holder: %w", errors.Join(err, file.Close()))
	}
	// A holder that has just begun is not read as the one before.
	return func() error { return errors.Join(names(file, ""), file.Close()) }, nil
}

// Holder says which process holds f, and false where none does. pid is 0
// of a holder that has not said it yet.
func (f Folder) Holder() (pid int, there bool) {
	if Ours(string(f), 0o077) != nil {
		return 0, false
	}
	lock, err := f.open(holderName, os.O_RDONLY)
	if err != nil {
		return 0, false
	}
	defer func() { _ = lock.Close() }()
	if free, err := tryLock(lock, together); err != nil || free {
		return 0, false
	}
	said, err := io.ReadAll(io.LimitReader(lock, 20))
	if err != nil {
		return 0, true
	}
	pid, err = strconv.Atoi(string(said))
	if err != nil || pid < 2 {
		return 0, true
	}
	return pid, true
}

// Runs says in f, until release is called or this process ends, that the
// Linux of the disk work may run. The process that holds the Linux calls it
// before the Linux starts, and release once it saw it stop. A lock that is
// removed is made anew within a second, for its file says nothing of the
// Linux once it is out of its place.
//
// The machine has its disk locked too, in a process of the system's that
// outlives a holder that is killed for a moment. So the disk says what this
// lock cannot: Runs is ErrRuns where a machine goes on having it. It is
// ErrRuns too where another holder goes on having the lock, and waits for
// neither longer than a moment.
func (f Folder) Runs(ctx context.Context, work string) (release func() error, err error) {
	if err := Ours(string(f), 0o077); err != nil {
		return nil, fmt.Errorf("the folder of the lock: %w", err)
	}
	if !filepath.IsAbs(work) {
		return nil, fmt.Errorf("lock that garam's Linux runs: %q is no path of its disk", work)
	}
	waiting, waited := context.WithTimeoutCause(ctx, lingers, ErrRuns)
	defer waited()
	file, err := f.lock(waiting, lockName)
	if err != nil {
		return nil, fmt.Errorf("lock that garam's Linux runs: %w", err)
	}
	if err := errors.Join(names(file, work), machineGone(ctx, work)); err != nil {
		return nil, fmt.Errorf("lock that garam's Linux runs: %w", errors.Join(err, file.Close()))
	}
	keeping, stop := context.WithCancel(context.WithoutCancel(ctx))
	kept := make(chan *os.File)
	go func() { kept <- f.keep(keeping, file, work) }()
	return sync.OnceValue(func() error {
		stop()
		return (<-kept).Close()
	}), nil
}

// lock waits until file is this holder's alone.
func (f Folder) lock(ctx context.Context, name string) (*os.File, error) {
	file, err := f.open(name, os.O_CREATE|os.O_RDWR)
	if err != nil {
		return nil, err
	}
	for {
		// An app that looks has it for a moment.
		locked, err := tryLock(file, alone)
		if locked {
			return file, nil
		}
		if err == nil {
			select {
			case <-time.After(10 * time.Millisecond):
				continue
			case <-ctx.Done():
				err = context.Cause(ctx)
			}
		}
		_ = file.Close()
		return nil, err
	}
}

// open opens the lock, which a holder writes over: a link in its place, or
// anything that is no file, is refused.
func (f Folder) open(name string, how int) (*os.File, error) {
	file, err := openItself(filepath.Join(string(f), name), how)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%s is no file", name)
	}
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

// keep has file, or one that takes its place, locked in f until ctx ends,
// and answers the last.
func (f Folder) keep(ctx context.Context, file *os.File, work string) *os.File {
	for {
		select {
		case <-ctx.Done():
			return file
		case <-time.After(stays):
		}
		if f.has(file) {
			continue
		}
		next, err := f.lock(ctx, lockName)
		if err != nil {
			continue
		}
		// Until it names the disk, it says nothing to an app that looks.
		if names(next, work) != nil {
			_ = next.Close()
			continue
		}
		_ = file.Close()
		file = next
	}
}

// has says whether file is the lock of f still.
func (f Folder) has(file *os.File) bool {
	mine, err := file.Stat()
	if err != nil {
		return false
	}
	there, err := os.Stat(filepath.Join(string(f), lockName))
	return err == nil && os.SameFile(mine, there)
}

// names has a lock say the disk of the Linux it is for.
func names(file *os.File, work string) error {
	if err := file.Truncate(0); err != nil {
		return err
	}
	_, err := file.WriteAt([]byte(work), 0)
	return err
}

// machineGone waits for the machine of a holder that was killed.
func machineGone(ctx context.Context, work string) error {
	ctx, cancel := context.WithTimeoutCause(ctx, lingers, ErrRuns)
	defer cancel()
	for {
		free, err := freeAt(work)
		if free || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Off says that the Linux is known not to run, and with it nothing that
// any app gave it is left there. It is false where that is not known, as
// in a folder with no lock, which may have been emptied while the Linux
// ran.
//
// It is of that moment: a Linux may start right after, with nothing of the
// one before in its memory. Whoever changes a disk of the Linux's has Runs
// for as long as that takes.
func (f Folder) Off() bool {
	if Ours(string(f), 0o077) != nil {
		return false
	}
	if _, err := os.Lstat(filepath.Join(string(f), unendedName)); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	lock, err := f.open(lockName, os.O_RDONLY)
	if err != nil {
		return false
	}
	defer func() { _ = lock.Close() }()
	if free, err := tryLock(lock, together); err != nil || !free {
		return false
	}
	work, err := io.ReadAll(lock)
	if err != nil {
		return false
	}
	free, err := freeAt(string(work))
	return err == nil && free
}
