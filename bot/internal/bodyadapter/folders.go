package bodyadapter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/internal/conversationfolder"
)

const (
	// workKept is how long the folder of work that garam gave is kept after its last turn.
	workKept = 30 * 24 * time.Hour
	// newSuffix ends the name of a folder that is being made, and goneSuffix of one that is being deleted.
	// Neither is a name a conversation's folder has, so none of them is ever opened.
	newSuffix  = ".new"
	goneSuffix = ".gone"
)

// errFull is a body whose volume has no room for one more conversation.
var errFull = errors.New("the bot's storage is nine tenths full, so no new conversation begins: " +
	"delete one that is no longer needed")

// folders are the conversations' folders on the body's volume (bot ADR 0160 decisions 5, 7 and 8).
type folders struct {
	// body is the folder of the volume.
	body string
	now  func() time.Time
	// full is whether the volume holding path is nine tenths full.
	full func(path string) (bool, error)
}

// refuseEarlier refuses the volume of a body whose core had the whole of it, which is not carried over: what
// was said there would be neither gone on with nor forgotten.
func refuseEarlier(body string) error {
	for _, name := range []string{recordName, "core", "core.db"} {
		_, err := os.Lstat(filepath.Join(body, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("look at the body's volume: %w", err)
		}

		return fmt.Errorf("the volume holds the body of an earlier version, which is not carried over: %s is there", name)
	}

	return nil
}

func newFolders(body string) folders {
	return folders{body: body, now: time.Now, full: nineTenthsFull}
}

func nineTenthsFull(path string) (bool, error) {
	var volume unix.Statfs_t
	if err := unix.Statfs(path, &volume); err != nil {
		return false, fmt.Errorf("read how full the body's volume is: %w", err)
	}

	return volume.Bavail*10 <= volume.Blocks, nil
}

func (f folders) path(folder string) string { return filepath.Join(f.body, folder) }

func (f folders) recordOf(folder string) string { return filepath.Join(f.body, folder, recordName) }

// read returns the record of folder, nil where there is no folder. errBroken says that the folder is not
// to be gone on with; after any other error it may be.
func (f folders) read(folder string) (*record, error) {
	found, err := os.Lstat(f.path(folder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look at the conversation's folder: %w", err)
	}
	if !found.IsDir() {
		return nil, errBroken
	}

	return readRecord(f.recordOf(folder))
}

// due is whether held is of work whose folder has been kept long enough.
func (f folders) due(held record) bool {
	return held.Kind == kindWork && f.now().Sub(held.Last) >= workKept
}

// make makes folder with a record of kind. The folder has its name once its record is in it.
func (f folders) make(folder string, kind kind) (record, error) {
	parent := filepath.Join(f.body, conversationfolder.Parent)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return record{}, fmt.Errorf("make the conversations' folder: %w", err)
	}
	full, err := f.full(parent)
	if err != nil {
		return record{}, err
	}
	if full {
		return record{}, errFull
	}
	next := f.path(folder) + newSuffix
	if err := os.RemoveAll(next); err != nil {
		return record{}, fmt.Errorf("make the conversation's folder: %w", err)
	}
	if err := os.Mkdir(next, 0o700); err != nil {
		return record{}, fmt.Errorf("make the conversation's folder: %w", err)
	}
	held := record{Kind: kind, Last: f.now()}
	if err := writeRecord(filepath.Join(next, recordName), held); err != nil {
		return record{}, err
	}
	if err := os.Rename(next, f.path(folder)); err != nil {
		return record{}, fmt.Errorf("make the conversation's folder: %w", err)
	}

	return held, conversationfolder.SyncFolder(parent)
}

// setAside takes its name from folder, which is not open, so nothing of it is opened again. deleteAside
// deletes it then.
func (f folders) setAside(folder string) error {
	if err := f.deleteAside(folder); err != nil {
		return err
	}
	err := os.Rename(f.path(folder), f.path(folder)+goneSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("set a conversation's folder aside: %w", err)
	}

	return conversationfolder.SyncFolder(filepath.Dir(f.path(folder)))
}

func (f folders) deleteAside(folder string) error {
	if err := os.RemoveAll(f.path(folder) + goneSuffix); err != nil {
		return fmt.Errorf("delete a conversation's folder: %w", err)
	}

	return nil
}

// remove deletes folder, which is not open.
func (f folders) remove(folder string) error {
	if err := f.setAside(folder); err != nil {
		return err
	}

	return f.deleteAside(folder)
}

// sweep deletes what was left of folders that were being made or deleted, and the folders of work that are
// due, but for the folder open. What cannot be read stays.
func (f folders) sweep(open string) error {
	entries, err := os.ReadDir(filepath.Join(f.body, conversationfolder.Parent))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the conversations' folder: %w", err)
	}
	var failed []error
	for _, entry := range entries {
		folder := conversationfolder.Parent + "/" + entry.Name()
		if strings.HasSuffix(folder, newSuffix) || strings.HasSuffix(folder, goneSuffix) {
			failed = append(failed, os.RemoveAll(f.path(folder)))
			continue
		}
		if folder == open || !conversationfolder.IsName(folder) {
			continue
		}
		if held, err := f.read(folder); err == nil && held != nil && f.due(*held) {
			failed = append(failed, f.remove(folder))
		}
	}

	return errors.Join(failed...)
}
