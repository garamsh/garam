package hostworkspace

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// HarnessLabel is the label a spec names its harness in where the harness is not claude-code. A
// spec without it is claude-code's, so a workspace made before the engines keeps its spec.
const HarnessLabel = "bot.garam.sh/harness"

// claudeHarness is the harness the provider's own Entrypoint and LoginDir belong to.
const claudeHarness = "claude-code"

// The most an engine's login folder holds: a login is a few small files, so a folder past these is
// not one, and a bot that fills its copy cannot fill the store with it.
const (
	maxLoginFiles = 64
	maxLoginBytes = 4 << 20
)

// Engine is one other harness's adapter and, where the owner's own login for that engine is used,
// where that login is (ADR 0064).
type Engine struct {
	// Entrypoint is the command each workspace of the harness starts.
	Entrypoint []string
	// Login is the owner's login for the engine; nil, the workspace has none.
	Login *EngineLogin
}

// EngineLogin is the place's login for one engine: a folder the daemon keeps, of which each
// workspace of that engine alone has a private copy.
type EngineLogin struct {
	// Store is the host folder that holds the login, the one this engine's and no other's. It is
	// never bound into a workspace.
	Store string
	// Path is where the engine reads the login, relative to the workspace's HOME, such as ".codex".
	Path string
	// Account answers who a login folder is signed in as, "" with an error where it holds no
	// login. Nil, the engine's login is copied into each workspace and the workspace's changes are
	// never written back.
	Account func(dir string) (string, error)
}

func (l *EngineLogin) valid() error {
	switch {
	case !filepath.IsAbs(l.Store) || filepath.Clean(l.Store) != l.Store || l.Store == "/":
		return fmt.Errorf("login store %q is not a clean absolute path below the root", l.Store)
	case l.Path == "" || filepath.IsAbs(l.Path) || filepath.Clean(l.Path) != l.Path || l.Path == "." || l.Path == ".." || strings.HasPrefix(l.Path, "../"):
		return fmt.Errorf("login path %q is not a path below HOME", l.Path)
	}

	return nil
}

// copyLogin copies the folder src to dst as a login folder: directories 0700, files 0600, owned by
// this account, and nothing but regular files and directories. A link, a device, a socket or a
// folder past the limits is refused without being followed, so what a workspace puts in its copy
// reaches nothing outside it.
func copyLogin(src, dst string) error {
	var files, total int64
	var walk func(src, dst string) error
	walk = func(src, dst string) error {
		fd, err := syscall.Open(src, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		if err != nil {
			return fmt.Errorf("the login folder holds a path that is not a folder: %w", err)
		}
		dir := os.NewFile(uintptr(fd), src)
		entries, err := dir.ReadDir(-1)
		dir.Close()
		if err != nil {
			return err
		}
		if err := os.Mkdir(dst, 0o700); err != nil {
			return err
		}
		for _, e := range entries {
			from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
			switch {
			case e.Type().IsDir():
				if err := walk(from, to); err != nil {
					return err
				}
			case e.Type().IsRegular():
				files++
				if files > maxLoginFiles {
					return errors.New("the login folder holds too many files")
				}
				n, err := copyFile(from, to)
				if err != nil {
					return err
				}
				if total += n; total > maxLoginBytes {
					return errors.New("the login folder is too large")
				}
			default:
				return fmt.Errorf("the login folder holds %s, which is neither a file nor a folder", e.Type())
			}
		}

		return nil
	}

	return walk(src, dst)
}

// copyFile copies one regular file, opened without following a link, to a new file of mode 0600.
func copyFile(src, dst string) (int64, error) {
	fd, err := syscall.Open(src, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0, fmt.Errorf("open a login file: %w", err)
	}
	in := os.NewFile(uintptr(fd), src)
	defer in.Close()
	if info, err := in.Stat(); err != nil || !info.Mode().IsRegular() {
		return 0, errors.New("the login folder holds a file that is not a regular file")
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the provider names the path
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, io.LimitReader(in, maxLoginBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}

	return n, err
}

// seedLogin makes the workspace's copy of the engine's login at dst from the store, in place of
// whatever was there: the store is the login, and a copy is only what the engine refreshes in it.
func seedLogin(l *EngineLogin, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if err := copyLogin(l.Store, dst); err != nil {
		_ = os.RemoveAll(dst)
		return fmt.Errorf("seed the %s login: %w", l.Path, err)
	}

	return nil
}

// ErrAccountChanged is what a write-back answers where the copy is signed in as another account
// than the store, or holds none.
var ErrAccountChanged = errors.New("hostworkspace: the workspace's login is not the store's account")

// writeBack replaces the store with the workspace's copy, where the copy is a clean login folder
// signed in as the store's own account. Anything else is refused and the store is left as it was.
// It never logs a file's content.
func writeBack(l *EngineLogin, src string) error {
	if l.Account == nil {
		return nil
	}
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	want, err := l.Account(l.Store)
	if err != nil {
		return fmt.Errorf("read the store's account: %w", err)
	}
	staged := l.Store + ".staged"
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := copyLogin(src, staged); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}
	got, err := l.Account(staged)
	if err != nil || got != want {
		_ = os.RemoveAll(staged)
		return ErrAccountChanged
	}
	old := l.Store + ".old"
	if err := os.RemoveAll(old); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}
	if err := os.Rename(l.Store, old); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}
	if err := os.Rename(staged, l.Store); err != nil {
		_ = os.Rename(old, l.Store)
		return err
	}

	return os.RemoveAll(old)
}

// ImportLogin makes the place's login for the harness from the folder the owner's own engine
// command left, from, in the store folder named for the harness under storeDir. It refuses a
// harness that is not an engine, a folder that is not a clean login folder (nothing is followed or
// kept that is not a regular file) and one the engine's account reader finds no login in. The store
// it replaces is replaced whole.
func ImportLogin(harness, from, storeDir string) error {
	where, ok := EnginePath[harness]
	if !ok {
		return fmt.Errorf("hostworkspace: %q is not an engine the host sandbox runs", harness)
	}
	if !filepath.IsAbs(storeDir) || filepath.Clean(storeDir) != storeDir {
		return fmt.Errorf("hostworkspace: login folder %q is not a clean absolute path", storeDir)
	}
	l := &EngineLogin{Store: filepath.Join(storeDir, harness), Path: where.Path, Account: where.Account}
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		return err
	}
	staged := l.Store + ".staged"
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := copyLogin(from, staged); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}
	if l.Account != nil {
		if _, err := l.Account(staged); err != nil {
			_ = os.RemoveAll(staged)
			return fmt.Errorf("%s holds no login of the engine's: %w", from, err)
		}
	}
	if err := os.RemoveAll(l.Store); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}

	return os.Rename(staged, l.Store)
}
