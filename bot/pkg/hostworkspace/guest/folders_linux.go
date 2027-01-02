package guest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// maxRequest bounds what a folder command reads of its request.
const maxRequest = 32 << 20

// folders runs the folder command name: it reads the command's request on in, does it and writes its
// answer on out.
func folders(name string, in io.Reader, out io.Writer) error {
	switch name {
	case "prepare":
		return reply(name, in, out, prepare)
	case "set-aside":
		return reply(name, in, out, setAside)
	case "records":
		return reply(name, in, out, records)
	case "copy-records":
		return reply(name, in, out, copyRecords)
	case "bundle":
		return reply(name, in, out, bundle)
	case "clone":
		return reply(name, in, out, clone)
	case "fetch-branch":
		return reply(name, in, out, fetchBranch)
	case "pack":
		return reply(name, in, out, pack)
	case "place":
		return reply(name, in, out, place)
	case "github-download":
		return reply(name, in, out, githubDownload)
	case "github-apply":
		return reply(name, in, out, githubApply)
	case "github-upload":
		return reply(name, in, out, githubUpload)
	case "unsaved":
		return reply(name, in, out, unsaved)
	default:
		return fmt.Errorf("unknown folder command %q", name)
	}
}

// reply reads a request on in, has do answer it and writes the answer on out.
func reply[Request, Answer any](name string, in io.Reader, out io.Writer, do func(Request) (Answer, error)) error {
	var req Request
	if err := json.NewDecoder(io.LimitReader(in, maxRequest)).Decode(&req); err != nil {
		return fmt.Errorf("%s: the request: %w", name, err)
	}
	answer, err := do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}

	return json.NewEncoder(out).Encode(answer)
}

// prepare readies the folders of the request and answers the state of the login file.
func prepare(req PrepareRequest) (PrepareAnswer, error) {
	var answer PrepareAnswer
	if req.Home != "" {
		if err := inFolder(req.Home, func(home folder) error { return home.realFolders(req.HomeFolders) }); err != nil {
			return answer, fmt.Errorf("the home: %w", err)
		}
	}
	if req.Engine != "" {
		err := inFolder(req.Engine, func(engine folder) error { return prepareEngine(engine, req, &answer) })
		if err != nil {
			return answer, fmt.Errorf("the engine folder: %w", err)
		}
	}
	if req.Login != nil {
		err := inFolder(req.Login.Path, func(login folder) error {
			var err error
			answer.Login, err = prepareLogin(login, *req.Login, &answer)
			return err
		})
		if err != nil {
			return answer, fmt.Errorf("the login folder: %w", err)
		}
	}
	if req.Empty != "" {
		err := inFolder(req.Empty, func(old folder) error { return old.empty(".", &answer) })
		if err != nil {
			return answer, fmt.Errorf("the folder to empty: %w", err)
		}
	}

	return answer, nil
}

// folder is an open folder a Bot could have written in. No call on it follows a link out of it.
type folder struct {
	*os.Root
	path string
}

// ownerAll is the owner's whole access. A Bot may have taken it from a folder, which keeps its owner
// from reading or emptying it.
const ownerAll = 0o700

// inFolder opens the folder at path, a mount point of the sandbox and so no link, and hands it to do.
func inFolder(path string, do func(folder) error) error {
	if err := os.Chmod(path, ownerAll); err != nil {
		return err
	}

	return readFolder(path, do)
}

// readFolder opens the folder at path as inFolder does and changes nothing of it, as one that is shown
// read-only needs.
func readFolder(path string, do func(folder) error) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()

	return do(folder{Root: root, path: path})
}

// open gives the folder at name, which is one and no link, back to its owner.
func (f folder) open(name string, info fs.FileInfo) error {
	if info.Mode().Perm()&ownerAll == ownerAll {
		return nil
	}

	return f.Chmod(name, ownerAll)
}

// remove takes out name and all below it. What cannot be removed is told in answer.
func (f folder) remove(name string, answer *PrepareAnswer) {
	if f.takeOut(name) != nil {
		answer.Left = append(answer.Left, filepath.Join(f.path, name))
	}
}

// TakeOut removes path and all below it, whatever access a Bot left on a
// folder there, and follows no link.
func TakeOut(path string) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()

	return folder{Root: root, path: filepath.Dir(path)}.takeOut(filepath.Base(path))
}

// takeOut removes name and all below it, whatever access a Bot left on a folder there.
func (f folder) takeOut(name string) error {
	if f.RemoveAll(name) == nil {
		return nil
	}
	// What cannot be opened is met again, and told, by the removal.
	_ = fs.WalkDir(f.FS(), name, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return nil
		}
		if info, err := f.Lstat(path); err == nil && info.IsDir() {
			_ = f.open(path, info)
		}
		return nil
	})

	return f.RemoveAll(name)
}

// empty takes everything out of the folder at name.
func (f folder) empty(name string, answer *PrepareAnswer) error {
	names, err := f.entries(name)
	if err != nil {
		return err
	}
	for _, entry := range names {
		f.remove(filepath.Join(name, entry), answer)
	}

	return nil
}

// realFolders makes each of folders a folder of its own, in place of anything else of that name.
func (f folder) realFolders(folders []string) error {
	for _, name := range folders {
		info, err := f.Lstat(name)
		if err == nil && info.IsDir() {
			if err := f.open(name, info); err != nil {
				return err
			}
			continue
		}
		if err == nil {
			err = f.Remove(name)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := f.Mkdir(name, ownerAll); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}

	return nil
}

func prepareEngine(engine folder, req PrepareRequest, answer *PrepareAnswer) error {
	names, err := engine.entries(".")
	if err != nil {
		return err
	}
	for _, name := range names {
		if matches(req.Remove, name) {
			engine.remove(name, answer)
		}
	}
	if req.Link == "" {
		return nil
	}
	info, err := engine.Lstat(req.Link)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case req.LinkTarget != "" || info.Mode()&fs.ModeSymlink != 0:
		engine.remove(req.Link, answer)
	}
	if req.LinkTarget == "" {
		return nil
	}

	return engine.Symlink(req.LinkTarget, req.Link)
}

// prepareLogin leaves the login file and the engine's own locks in the folder, and answers the state
// of the login file.
func prepareLogin(root folder, login LoginFolder, answer *PrepareAnswer) (LoginFile, error) {
	if login.Folder != "" {
		if err := root.realFolders([]string{login.Folder}); err != nil {
			return LoginFile{}, err
		}
	}
	kept := 0
	for _, dir := range []string{".", login.Folder} {
		if dir == "" {
			continue
		}
		names, err := root.entries(dir)
		if err != nil {
			return LoginFile{}, err
		}
		for _, name := range names {
			if path := filepath.Join(dir, name); path != login.Folder {
				if err := cleanLoginEntry(root, login, path, &kept, answer); err != nil {
					return LoginFile{}, err
				}
			}
		}
	}
	info, err := root.Lstat(login.File)
	if errors.Is(err, fs.ErrNotExist) {
		return LoginFile{}, nil
	}
	if err != nil {
		return LoginFile{}, err
	}
	if !info.Mode().IsRegular() {
		return LoginFile{}, nil
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return LoginFile{}, errors.New("the login file's state is not readable")
	}

	return LoginFile{Present: true, Inode: stat.Ino, Changed: stat.Ctim.Nano(), Size: info.Size()}, nil
}

// cleanLoginEntry removes what is at path in the login folder unless it is the login file or the
// engine's own beside it, which a workspace may use now. kept counts the files it left.
func cleanLoginEntry(root folder, login LoginFolder, path string, kept *int, answer *PrepareAnswer) error {
	info, err := root.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	file := info.Mode().IsRegular()
	switch {
	case file && path == login.File:
		return nil
	case login.Unused:
	case file && matches(login.Keep, path) && info.Size() <= maxKeptSize && *kept < maxKept:
		*kept++
		return nil
	case file && matches(login.LockFiles, path) && root.emptyFile(path, info) == nil:
		return nil
	case info.IsDir() && matches(login.Locks, path):
		if err := root.open(path, info); err != nil {
			return err
		}
		if err := root.empty(path, answer); err != nil {
			return err
		}
		if now := time.Now(); info.ModTime().After(now.Add(datedAhead)) {
			longAgo := now.Add(-abandoned)
			return root.Chtimes(path, longAgo, longAgo)
		}
		return nil
	}
	root.remove(path, answer)

	return nil
}

// abandoned is an age at which an engine takes over a lock: Claude Code 2.1.354 waits for one dated
// now and takes over one of an hour.
const abandoned = time.Hour

// datedAhead is how far ahead of now an engine may date a lock it holds: Claude Code 2.1.354 dates one to
// the next full second. One dated an hour ago while it is held has two engines renew one login.
const datedAhead = 5 * time.Second

// maxKept and maxKeptSize bound the files of LoginFolder.Keep. A login is some kilobytes, and each
// workspace that renews it writes one or two at once.
const (
	maxKept     = 16
	maxKeptSize = 64 << 10
)

// emptyFile empties the regular file at name. One of more names than this may be the login file
// itself, and is refused.
func (f folder) emptyFile(name string, info fs.FileInfo) error {
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Nlink != 1 {
		return errors.New("the file has another name")
	}
	if info.Size() == 0 {
		return nil
	}
	if err := f.Chmod(name, 0o600); err != nil {
		return err
	}
	file, err := f.OpenFile(name, os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}

	return file.Close()
}

// entries are the names in the folder at name.
func (f folder) entries(name string) ([]string, error) {
	dir, err := f.Open(name)
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	return dir.Readdirnames(-1)
}

// matches reports whether name matches one of patterns.
func matches(patterns []string, name string) bool {
	for _, pattern := range patterns {
		if ok, err := filepath.Match(pattern, name); ok && err == nil {
			return true
		}
	}

	return false
}
