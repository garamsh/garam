package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// Where the sandbox that sets a folder aside, or reads and copies an engine's records, shows them.
const (
	movingMount = "/folders/moving"
	recordMount = "/folders/records"
)

// movingFolder is the folder of Config.Logins a folder is in while SetAside empties it. It is no
// harness's name.
const movingFolder = "moving"

// ErrLeftBehind is a folder that is there again after it was set aside. It stays as it is, and no later
// call sets it aside: the account goes on with its login folder, signed in anew where it has none, and
// what the folder holds since is the caller's to copy (Records) and to tell the person of.
var ErrLeftBehind = errors.New("the folder was set aside before")

// SetAside makes the login folder of a claude-code account out of folder, the whole Claude Code folder
// workspaces shared before (bot ADR 0109): the login file goes to the account's login folder and all
// else to the folder aside, which no workspace is shown. No file is opened or deleted. Cut short, it
// goes on where it stopped when it is called again, and once done it does nothing. It refuses where a
// workspace runs on the account, one of before the login folders included (Shown), and where that
// cannot be told. The three folders are of one file system. Where folder is there again after it was
// set aside, as an older daemon makes it, it is left as it is and the answer is ErrLeftBehind, unless
// it holds a login alone and the account has no login folder.
func (p *Provider) SetAside(ctx context.Context, account, folder, aside string) error {
	if !accountID.MatchString(account) {
		return fmt.Errorf("the account %q is not one this place keeps", account)
	}
	login := *Profiles[ClaudeHarness].Account
	moving := filepath.Join(p.cfg.Logins, movingFolder, account)
	place := filepath.Join(p.cfg.Logins, ClaudeHarness, account)
	for _, dir := range []string{moving, filepath.Dir(place), filepath.Dir(aside)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	lock := p.accounts.of(ClaudeHarness + "/" + account)
	lock.Lock()
	defer lock.Unlock()
	used, alone, err := lockLogin(ctx, place, false)
	if err != nil {
		return err
	}
	defer used.Close()
	if !alone {
		return fmt.Errorf("a workspace runs on the account %q, whose folder is not set aside then", account)
	}
	for _, dir := range []string{folder, filepath.Join(moving, login.Folder)} {
		if err := Shown(ClaudeHarness, dir); err != nil {
			return err
		}
	}
	done, err := isFolder(aside)
	if err != nil {
		return err
	}
	if there, err := isFolder(folder); err != nil {
		return err
	} else if there {
		if kept, err := holdsAny(place, login.Folder); err != nil {
			return err
		} else if kept {
			return fmt.Errorf("%w: %s is there beside the account's login folder", ErrLeftBehind, folder)
		}
		if done {
			if err := holdsLoginAlone(folder, login.File); err != nil {
				return errors.Join(ErrLeftBehind, err)
			}
		}
	}
	// A folder is renamed by its name in a folder no workspace writes in, so no link is followed.
	if err := renameFolder(folder, filepath.Join(moving, login.Folder)); err != nil {
		return err
	}
	if there, err := isFolder(filepath.Join(moving, login.Folder)); err != nil || !there {
		return errors.Join(err, removeEmpty(moving))
	}
	if !done {
		req := guest.SetAsideRequest{Path: movingMount, Folder: login.Folder, Aside: "aside", File: login.File}
		var answer struct{}
		if err := p.folderCommand(ctx, "set-aside", []string{"--bind", moving, movingMount}, req, &answer); err != nil {
			return err
		}
		if err := renameFolder(filepath.Join(moving, "aside"), aside); err != nil {
			return err
		}
	}
	// The next start removes all else from the login folder.
	if err := holdsLoginAlone(filepath.Join(moving, login.Folder), login.File); err != nil {
		return err
	}
	if err := os.MkdirAll(place, 0o700); err != nil {
		return err
	}
	if err := renameFolder(filepath.Join(moving, login.Folder), filepath.Join(place, login.Folder)); err != nil {
		return err
	}

	return removeEmpty(moving)
}

// holdsLoginAlone refuses a folder that holds anything but the login file. No workspace writes in the
// folder dir is in, so dir is no link.
func holdsLoginAlone(dir, file string) error {
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // a folder is searched by its owner
		return err
	}
	all, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range all {
		if entry.Name() != file || !entry.Type().IsRegular() {
			return fmt.Errorf("%s holds more than a login, and what it held before is set aside already", dir)
		}
	}

	return nil
}

// holdsAny reports whether the account's login folder at place holds anything. The empty folder below
// it that a login goes in is nothing, and is removed: the call follows no link a workspace left there.
func holdsAny(place, folder string) (bool, error) {
	if there, err := isFolder(place); err != nil || !there {
		return false, err
	}
	err := syscall.Rmdir(filepath.Join(place, folder))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	all, err := os.ReadDir(place)

	return len(all) > 0, err
}

// isFolder reports whether a folder, and no link, is at path; anything else there is an error.
func isFolder(path string) (bool, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case !info.IsDir():
		return false, fmt.Errorf("%s is no folder", path)
	}

	return true, nil
}

// renameFolder moves the folder from to the name to, where there is one at from. A folder its owner
// cannot write in, as a workspace may leave it, is not moved to another, so its owner's access is
// given back first. No workspace writes in the folder from is in, so what is opened is no link.
func renameFolder(from, to string) error {
	if there, err := isFolder(from); err != nil || !there {
		return err
	}
	if err := os.Chmod(from, 0o700); err != nil { //nolint:gosec // a folder is searched by its owner
		return err
	}

	return os.Rename(from, to)
}

func removeEmpty(dir string) error {
	if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// Records answers the records the engine keeps in folder, its whole folder, of the runs a workspace
// had: those whose working folder is the workspace's or below it. Any other record is the person's
// own and is not answered. It answers too how many files and folders could not be read. The folder is
// shown read-only.
func (p *Provider) Records(ctx context.Context, harness, folder string) ([]Record, int, error) {
	kind := Profiles[harness].Records
	if kind == "" {
		return nil, 0, fmt.Errorf("the engine %q keeps no records that are told apart", harness)
	}
	if there, err := isFolder(folder); err != nil || !there {
		return nil, 0, err
	}
	var answer guest.RecordsAnswer
	req := guest.RecordsRequest{Path: recordMount, Kind: kind, Root: v1alpha1.DataPath}
	if err := p.folderCommand(ctx, "records", []string{"--ro-bind", folder, recordMount}, req, &answer); err != nil {
		return nil, 0, err
	}

	return answer.Records, answer.Unread, nil
}

// CopyRecords puts the records at paths, of those Records answered of folder, in the engine folder of
// the workspace, which need not be made yet and does not run, and answers how many files it put and how
// many files and folders it could not read. A path that is no Record's is refused. The records stay in
// folder, which is shown read-only. A file is put whole or not at all, and one the workspace has
// already is left as it is, so a copy that was cut short is finished by another.
func (p *Provider) CopyRecords(ctx context.Context, name v1alpha1.Name, harness, folder string, paths []string) (files, unread int, err error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return 0, 0, err
	}
	kind := Profiles[harness].Records
	if kind == "" {
		return 0, 0, fmt.Errorf("the engine %q keeps no records that are told apart", harness)
	}
	start := p.starts.of(string(name))
	start.Lock()
	defer start.Unlock()
	p.mu.Lock()
	proc := p.live[name]
	p.mu.Unlock()
	if proc != nil && proc.alive() {
		return 0, 0, fmt.Errorf("the workspace %s runs, and its engine's records are not copied then", name)
	}
	engine := p.layout(name, false).engine
	if err := os.MkdirAll(engine, 0o700); err != nil {
		return 0, 0, err
	}
	var answer guest.CopyAnswer
	req := guest.CopyRequest{From: recordMount, To: readyEngine, Kind: kind, Root: v1alpha1.DataPath, Paths: paths}
	binds := []string{"--ro-bind", folder, recordMount, "--bind", engine, readyEngine}
	if err := p.folderCommand(ctx, "copy-records", binds, req, &answer); err != nil {
		return 0, 0, fmt.Errorf("copy the %s records: %w", harness, err)
	}

	return answer.Files, answer.Unread, nil
}
