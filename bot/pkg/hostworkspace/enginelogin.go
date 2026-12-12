package hostworkspace

import (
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
	"syscall"
)

// storeMu orders every change of a login's store and every read of it that must not see one half
// made: a workspace's seed and write-back, an import, and the daemon's own sign-in and verification
// of an engine's login. One daemon owns its stores, so one lock is enough.
var storeMu sync.Mutex

// HarnessLabel is the label a spec names its harness in where the harness is not claude-code. A
// spec without it is claude-code's, so a workspace made before the engines keeps its spec.
const HarnessLabel = "bot.garam.sh/harness"

// claudeHarness is the harness the provider's own Entrypoint and LoginDir belong to.
const claudeHarness = "claude-code"

// maxLoginBytes is the most one login file holds: a login is a small file, and a bot that fills its
// copy cannot fill the store with it.
const maxLoginBytes = 1 << 20

// Engine is one other harness's adapter and, where the owner's own login for that engine is used,
// where that login is (ADR 0064).
type Engine struct {
	// Entrypoint is the command each workspace of the harness starts.
	Entrypoint []string
	// Login is the owner's login for the engine; nil, the workspace has none.
	Login *EngineLogin
}

// EngineLogin is the place's login for one engine: the engine's login files, kept in a folder of
// the daemon's, of which each workspace of that engine alone has a private copy.
type EngineLogin struct {
	// Store is the host folder that holds the login files, this engine's and no other's. It is never
	// bound into a workspace.
	Store string
	// Path is the folder the engine reads its login in, relative to the workspace's HOME, such as
	// ".codex".
	Path string
	// Files are the engine's login files in that folder, by base name, such as "auth.json". Only
	// these are copied, in either direction: the engine's configuration, history and sessions stay
	// in the workspace that made them.
	Files []string
	// Account answers who a folder of the login files is signed in as, "" with an error where it
	// holds no login it can prove an account for. Nil, the login is copied into each workspace and
	// a workspace's changes are never written back.
	Account func(dir string) (string, error)
}

func (l *EngineLogin) valid() error {
	switch {
	case !filepath.IsAbs(l.Store) || filepath.Clean(l.Store) != l.Store || l.Store == "/":
		return fmt.Errorf("login store %q is not a clean absolute path below the root", l.Store)
	case l.Path == "" || filepath.IsAbs(l.Path) || filepath.Clean(l.Path) != l.Path || l.Path == "." || l.Path == ".." || strings.HasPrefix(l.Path, "../"):
		return fmt.Errorf("login path %q is not a path below HOME", l.Path)
	case len(l.Files) == 0:
		return errors.New("no login file")
	}
	for _, f := range l.Files {
		if f == "" || f != filepath.Base(f) || f == "." || f == ".." {
			return fmt.Errorf("login file %q is not a base name", f)
		}
	}

	return nil
}

// Errors of a write-back.
var (
	// ErrAccountChanged is what a write-back answers where the copy is signed in as another account
	// than the store, or holds none.
	ErrAccountChanged = errors.New("hostworkspace: the workspace's login is not the store's account")
	// ErrStoreMoved is what a write-back answers where the store changed since the workspace's copy
	// was made, such as another workspace's refresh: the newer login is kept.
	ErrStoreMoved = errors.New("hostworkspace: the store changed since the workspace's copy was made")
)

// loginFiles reads the login files of dir, each opened without following a link and a regular
// file: a file that is missing, a link, another kind or past the limit is refused. Any other file of
// dir is not read.
func loginFiles(dir string, names []string) (map[string][]byte, error) {
	out := make(map[string][]byte, len(names))
	for _, name := range names {
		fd, err := syscall.Open(filepath.Join(dir, name), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err != nil {
			return nil, fmt.Errorf("open the login file %s: %w", name, err)
		}
		f := os.NewFile(uintptr(fd), name)
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return nil, fmt.Errorf("the login file %s is not a regular file", name)
		}
		raw, err := io.ReadAll(io.LimitReader(f, maxLoginBytes+1))
		f.Close()
		if err != nil || len(raw) > maxLoginBytes {
			return nil, fmt.Errorf("the login file %s cannot be read or is too large", name)
		}
		out[name] = raw
	}

	return out, nil
}

// digestOf is a digest of the login files, by name, so that two logins are compared without either
// being kept or logged.
func digestOf(files map[string][]byte, names []string) string {
	h := sha256.New()
	for _, name := range names {
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(files[name]))
		h.Write(files[name])
	}

	return hex.EncodeToString(h.Sum(nil))
}

// writeLoginDir makes dir, which is not there, with the files: the folder 0700 and each file 0600.
func writeLoginDir(dir string, files map[string][]byte) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	for name, raw := range files {
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
			return err
		}
	}

	return nil
}

// plainDir walks rel below root, which the provider made, and answers whether every folder on the way
// is a real folder: a link or a file on the way is an error, and a folder that is not there is
// (false, nil). Nothing is followed, so a link a workspace planted in its own folder leads nowhere.
func plainDir(root, rel string) (bool, error) {
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case err != nil:
			return false, err
		case !info.IsDir():
			return false, fmt.Errorf("%s is %s, not a folder", rel, info.Mode().Type())
		}
	}

	return true, nil
}

// ensureDir makes the folder rel below root as a real folder, keeping what is in it. A link or a
// file a workspace left in the place of a folder on the way is removed as itself, never followed.
func ensureDir(root, rel string) (string, error) {
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		switch {
		case err == nil && info.IsDir():
			continue
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return "", err
		case err == nil:
			if err := os.RemoveAll(cur); err != nil {
				return "", err
			}
		}
		if err := os.Mkdir(cur, 0o700); err != nil {
			return "", err
		}
	}

	return cur, nil
}

// putLoginFile writes one login file, 0600, in place of what was there: a link or a file a
// workspace put at its name is removed as itself, and the new file is made with no link followed.
func putLoginFile(dir, name string, raw []byte) error {
	path := filepath.Join(dir, name)
	if err := os.RemoveAll(path); err != nil {
		return err
	}
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), path)
	_, err = f.Write(raw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	return err
}

// swapStore replaces the store with the staged folder, keeping the old one until the new is in
// place so that a crash leaves one of them, which recoverStore puts back.
func swapStore(store, staged string) error {
	old := store + ".old"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(store, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, store); err != nil {
		_ = os.Rename(old, store)
		return err
	}

	return os.RemoveAll(old)
}

// recoverStore puts the old store back where a swap ended between its two renames.
func recoverStore(store string) {
	if _, err := os.Lstat(store); errors.Is(err, fs.ErrNotExist) {
		_ = os.Rename(store+".old", store)
	}
}

// seedLogin makes the workspace's copy of the engine's login: the login files, written over the
// workspace's own at the engine's folder below dataDir, which is made where it is not there. What
// else the engine keeps in that folder, its configuration and history, is the workspace's own and
// stays. It answers the
// digest of what it copied, which a write-back is compared with. The caller holds the logins' lock.
func seedLogin(l *EngineLogin, dataDir, rel string) (string, error) {
	recoverStore(l.Store)
	files, err := loginFiles(l.Store, l.Files)
	if err != nil {
		return "", fmt.Errorf("seed the %s login: %w", l.Path, err)
	}
	dir, err := ensureDir(dataDir, rel)
	if err != nil {
		return "", fmt.Errorf("seed the %s login: %w", l.Path, err)
	}
	for name, raw := range files {
		if err := putLoginFile(dir, name, raw); err != nil {
			return "", fmt.Errorf("seed the %s login: %w", l.Path, err)
		}
	}

	return digestOf(files, l.Files), nil
}

// writeBack replaces the store with the login files the workspace's copy holds now, where
//   - no folder on the way to the copy and no login file is a link, and the files are regular;
//   - the store is still what the copy was seeded from, so a login another workspace refreshed since
//     is not overwritten;
//   - the copy is signed in as the store's account.
//
// Anything else is refused and leaves the store as it was. A copy no change was made to writes
// nothing. Only the login files are read: no other file of the copy is. It logs nothing and the
// errors it answers carry no file's content. The caller holds the logins' lock.
func writeBack(l *EngineLogin, dataDir, rel, seeded string) error {
	if l.Account == nil {
		return nil
	}
	there, err := plainDir(dataDir, rel)
	if err != nil {
		return err
	}
	if !there {
		return nil
	}
	files, err := loginFiles(filepath.Join(dataDir, rel), l.Files)
	if err != nil {
		return err
	}
	recoverStore(l.Store)
	current, err := loginFiles(l.Store, l.Files)
	if err != nil {
		return fmt.Errorf("read the store: %w", err)
	}
	switch {
	case digestOf(current, l.Files) != seeded:
		return ErrStoreMoved
	case digestOf(files, l.Files) == seeded:
		return nil
	}
	// Whose login the store holds is what the import recorded from the owner's own, not what the
	// store's files say now: the files the copy would replace.
	recorded, err := os.ReadFile(filepath.Join(l.Store, accountFile))
	if err != nil || len(recorded) == 0 {
		return fmt.Errorf("the store records no account: %w", ErrAccountChanged)
	}
	want := string(recorded)
	staged := l.Store + ".writeback"
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := writeLoginDir(staged, files); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}
	got, err := l.Account(staged)
	if err != nil || got != want {
		_ = os.RemoveAll(staged)
		return ErrAccountChanged
	}
	if err := os.WriteFile(filepath.Join(staged, accountFile), recorded, 0o600); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}

	return swapStore(l.Store, staged)
}

// ImportLogin makes the place's login for the harness from the login files the owner's own engine
// command left in from, in the store folder named for the harness under storeDir. Only the login
// files are read. It refuses a harness that is not an engine with a known login, a link, and a
// folder the engine's account reader finds no provable account in. The store it replaces is
// replaced whole.
func ImportLogin(harness, from, storeDir string) error {
	where, ok := EnginePath[harness]
	if !ok {
		return fmt.Errorf("hostworkspace: %q is not an engine whose login location is known", harness)
	}
	if !filepath.IsAbs(storeDir) || filepath.Clean(storeDir) != storeDir {
		return fmt.Errorf("hostworkspace: login folder %q is not a clean absolute path", storeDir)
	}
	files, err := loginFiles(from, where.Files)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(storeDir, 0o700); err != nil {
		return err
	}
	store := filepath.Join(storeDir, harness)
	staged := store + ".import"
	if err := os.RemoveAll(staged); err != nil {
		return err
	}
	if err := writeLoginDir(staged, files); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}
	account, err := where.Account(staged)
	if err != nil {
		_ = os.RemoveAll(staged)
		return fmt.Errorf("%s holds no login of the engine's: %w", from, err)
	}
	if err := os.WriteFile(filepath.Join(staged, accountFile), []byte(account), 0o600); err != nil {
		_ = os.RemoveAll(staged)
		return err
	}

	return swapStore(store, staged)
}

// ErrNoLogin is what ReadLogin answers for a store that holds no login.
var ErrNoLogin = errors.New("hostworkspace: the store holds no login")

// ReadLogin reads the place's login for harness from its store folder under storeDir and answers a
// digest of the login files and whose account they are signed in as. It answers ErrNoLogin where the
// store holds none, and another error where it holds files that are no provable login of the engine.
// It reads the login files alone, refusing a link, and prints nothing of them.
func ReadLogin(harness, storeDir string) (digest, account string, err error) {
	where, ok := EnginePath[harness]
	if !ok {
		return "", "", fmt.Errorf("hostworkspace: %q is not an engine whose login location is known", harness)
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	store := filepath.Join(storeDir, harness)
	recoverStore(store)
	if _, err := os.Lstat(store); errors.Is(err, fs.ErrNotExist) {
		return "", "", ErrNoLogin
	}
	files, err := loginFiles(store, where.Files)
	if err != nil {
		return "", "", err
	}
	account, err = where.Account(store)
	if err != nil {
		return "", "", err
	}

	return digestOf(files, where.Files), account, nil
}

// LoginCopy is one private copy of the place's login for an engine, in a home folder of its own: the
// engine's login files at the engine's path below home, seeded from the store and written back to it
// under the rules of ADR 0064 decision 4. The daemon's own runs of an engine, its sign-in and its
// verification, work on a copy as a workspace does, so no run holds the store itself.
type LoginCopy struct {
	login  *EngineLogin
	home   string
	seeded string
}

// NewLoginCopy seeds a copy of harness's login from storeDir into home, which is a folder the caller
// made.
func NewLoginCopy(harness, storeDir, home string) (*LoginCopy, error) {
	where, ok := EnginePath[harness]
	if !ok {
		return nil, fmt.Errorf("hostworkspace: %q is not an engine whose login location is known", harness)
	}
	login := &EngineLogin{Store: filepath.Join(storeDir, harness), Path: where.Path, Files: where.Files, Account: where.Account}
	if err := login.valid(); err != nil {
		return nil, err
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	seeded, err := seedLogin(login, home, login.Path)
	if err != nil {
		return nil, err
	}

	return &LoginCopy{login: login, home: home, seeded: seeded}, nil
}

// Dir is the folder of the copy's login files.
func (c *LoginCopy) Dir() string { return filepath.Join(c.home, c.login.Path) }

// WriteBack writes the copy's login back to the store where ADR 0064 decision 4 allows it.
func (c *LoginCopy) WriteBack() error {
	storeMu.Lock()
	defer storeMu.Unlock()

	return writeBack(c.login, c.home, c.login.Path, c.seeded)
}

// ImportLoginFrom is ImportLogin under the stores' lock, for the daemon's own sign-in.
func ImportLoginFrom(harness, from, storeDir string) error {
	storeMu.Lock()
	defer storeMu.Unlock()

	return ImportLogin(harness, from, storeDir)
}
