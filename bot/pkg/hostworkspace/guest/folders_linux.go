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
)

// maxRequest bounds what a folder command reads of its request.
const maxRequest = 32 << 20

// prepare reads a PrepareRequest on in, does it and writes a PrepareAnswer on out.
func prepare(in io.Reader, out io.Writer) error {
	var req PrepareRequest
	if err := json.NewDecoder(io.LimitReader(in, maxRequest)).Decode(&req); err != nil {
		return fmt.Errorf("prepare: the request: %w", err)
	}
	if req.Home != "" {
		if err := inFolder(req.Home, func(home *os.Root) error { return realFolders(home, req.HomeFolders) }); err != nil {
			return fmt.Errorf("prepare: the home: %w", err)
		}
	}
	if req.Engine != "" {
		if err := inFolder(req.Engine, func(engine *os.Root) error { return prepareEngine(engine, req) }); err != nil {
			return fmt.Errorf("prepare: the engine folder: %w", err)
		}
	}
	var answer PrepareAnswer
	if req.Login != nil {
		err := inFolder(req.Login.Path, func(login *os.Root) error {
			var err error
			answer.Login, err = prepareLogin(login, *req.Login)
			return err
		})
		if err != nil {
			return fmt.Errorf("prepare: the login folder: %w", err)
		}
	}

	return json.NewEncoder(out).Encode(answer)
}

// inFolder opens the folder at path and hands it to do.
func inFolder(path string, do func(*os.Root) error) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()

	return do(root)
}

// realFolders makes each of folders a folder of its own, in place of anything else of that name.
func realFolders(root *os.Root, folders []string) error {
	for _, folder := range folders {
		info, err := root.Lstat(folder)
		if err == nil && info.IsDir() {
			continue
		}
		if err == nil {
			err = root.Remove(folder)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := root.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}

	return nil
}

func prepareEngine(engine *os.Root, req PrepareRequest) error {
	names, err := entries(engine, ".")
	if err != nil {
		return err
	}
	for _, name := range names {
		if matches(req.Remove, name) {
			if err := engine.RemoveAll(name); err != nil {
				return err
			}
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
		if err := engine.RemoveAll(req.Link); err != nil {
			return err
		}
	}
	if req.LinkTarget == "" {
		return nil
	}

	return engine.Symlink(req.LinkTarget, req.Link)
}

// prepareLogin leaves the login file and the engine's own locks in the folder, and answers the state
// of the login file.
func prepareLogin(root *os.Root, login LoginFolder) (LoginFile, error) {
	if login.Folder != "" {
		if err := realFolders(root, []string{login.Folder}); err != nil {
			return LoginFile{}, err
		}
	}
	for _, folder := range []string{".", login.Folder} {
		if folder == "" {
			continue
		}
		names, err := entries(root, folder)
		if err != nil {
			return LoginFile{}, err
		}
		for _, name := range names {
			path := filepath.Join(folder, name)
			if path == login.Folder {
				continue
			}
			info, err := root.Lstat(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return LoginFile{}, err
			}
			regular := info.Mode().IsRegular()
			if path == login.File && regular || matches(login.Keep, path) && (regular || info.IsDir()) {
				continue
			}
			if err := root.RemoveAll(path); err != nil {
				return LoginFile{}, err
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

// entries are the names in the folder of root.
func entries(root *os.Root, folder string) ([]string, error) {
	dir, err := root.Open(folder)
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
