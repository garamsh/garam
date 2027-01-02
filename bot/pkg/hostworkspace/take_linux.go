package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// takeGrace is what a run is given to end before its folder is moved.
const takeGrace = 10 * time.Second

// workRecords are the entries of an engine's folder that the engine writes as it works, and not as it
// merely starts.
var workRecords = []string{"projects", "sessions", "archived_sessions", "history.jsonl", "transcripts", "storage"}

// Take moves the folder that from has under the name was to the name name here. It deletes nothing: where
// both names have a folder, name has the one the Bot worked in last and the other stays with from under
// was, which kept reports. Both runs end first. Where it fails each folder is where it was. The sharers of was,
// none of which runs, name name from then on.
func (p *Provider) Take(ctx context.Context, from v1alpha1.Provider, was, name v1alpha1.Name) (kept bool, err error) {
	src, ok := from.(*Provider)
	if !ok {
		return false, fmt.Errorf("%w: a folder of another kind of provider", v1alpha1.ErrUnsupported)
	}
	for _, n := range []v1alpha1.Name{was, name} {
		if _, err := v1alpha1.ParseName(string(n)); err != nil {
			return false, err
		}
	}
	if _, err := src.cfg.load(was); errors.Is(err, v1alpha1.ErrNotFound) {
		// A move a daemon did not live to finish left the sharers naming the
		// folder it moved from.
		if _, err := p.cfg.load(name); errors.Is(err, v1alpha1.ErrNotFound) {
			return false, nil
		} else if err != nil {
			return false, err
		}

		return false, errors.Join(src.renameHome(was, name), p.renameHome(was, name))
	} else if err != nil {
		return false, err
	}
	for _, side := range []struct {
		p    *Provider
		name v1alpha1.Name
	}{{src, was}, {p, name}} {
		lock := side.p.starts.of(string(side.name))
		if err := lockIn(ctx, lock); err != nil {
			return false, err
		}
		defer lock.Unlock()
		// Its sharers name it as it is named now.
		home := side.p.homes.of(string(side.name))
		if err := lockIn(ctx, home); err != nil {
			return false, err
		}
		defer home.Unlock()
		if err := side.p.unshared(side.name); err != nil {
			return false, err
		}
		if err := side.p.endRun(ctx, side.name); err != nil {
			return false, err
		}
	}
	// A sharer moves between the two places as its own egress does, so it may be at either.
	defer func() {
		if err == nil {
			err = errors.Join(src.renameHome(was, name), p.renameHome(was, name))
		}
	}()
	old, held := src.cfg.dir(was), p.cfg.dir(name)
	if _, err := p.cfg.load(name); errors.Is(err, v1alpha1.ErrNotFound) {
		// A folder with no record holds no workspace; the rename takes its place only where it is empty.
		return false, os.Rename(old, held)
	} else if err != nil {
		return false, err
	}
	if !workedAt(old).After(workedAt(held)) {
		return true, nil
	}

	return true, unix.Renameat2(unix.AT_FDCWD, old, unix.AT_FDCWD, held, unix.RENAME_EXCHANGE)
}

// endRun records the workspace as one that is not to run and waits for its run to end. The caller holds
// its lock of p.starts. A name with no workspace is done.
func (p *Provider) endRun(ctx context.Context, name v1alpha1.Name) error {
	p.mu.Lock()
	proc := p.live[name]
	p.mu.Unlock()
	if _, err := p.stop(name, takeGrace, true); err != nil && !errors.Is(err, v1alpha1.ErrNotFound) {
		return err
	}
	if proc == nil {
		return nil
	}
	select {
	case <-proc.done:
	case <-ctx.Done():
		return fmt.Errorf("the run of %s has not ended: %w", name, ctx.Err())
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.live[name] == proc {
		delete(p.live, name)
	}

	return nil
}

// workedAt is when the Bot last wrote in the workspace's folder: the newest change of a file of its data,
// or of what an engine keeps of its work. What the provider and an engine write as a run starts does not
// count. A file that cannot be read counts for nothing.
func workedAt(dir string) time.Time {
	var newest time.Time
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil //nolint:nilerr // an unreadable folder counts for nothing
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || !ofWork(filepath.ToSlash(rel)) {
			return nil //nolint:nilerr // as above
		}
		if info, err := entry.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}

		return nil
	})

	return newest
}

// ofWork reports whether the file at rel, below a workspace's folder, is one the Bot's work writes.
func ofWork(rel string) bool {
	for _, folder := range engineFolders {
		if below, ok := strings.CutPrefix(rel, folder+"/"); ok {
			first, _, _ := strings.Cut(below, "/")

			return slices.Contains(workRecords, first)
		}
	}

	return strings.HasPrefix(rel, "data/")
}
