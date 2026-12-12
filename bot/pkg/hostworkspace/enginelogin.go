package hostworkspace

import (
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
	// Harness is the engine, whose refresh token the daemon alone holds: a workspace's copy carries
	// none (bot ADR 0069). It names a harness the daemon knows how to renew a login of.
	Harness string
	// Accounts is the folder that holds one folder for each further account of the engine, each laid
	// out as Store is (login files and the `.account` record), the daemon's own and never bound into
	// a workspace (bot ADR 0070). Empty, the engine has no accounts beside Store. A workspace is seeded
	// from the account its LabelAccount label names.
	Accounts string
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
	case l.Account == nil:
		return errors.New("no account reader: a login that proves no account is not copied")
	}
	if _, ok := tokensOf[l.Harness]; !ok {
		return fmt.Errorf("harness %q has no refresh the daemon performs", l.Harness)
	}
	for _, f := range l.Files {
		if f == "" || f != filepath.Base(f) || f == "." || f == ".." {
			return fmt.Errorf("login file %q is not a base name", f)
		}
	}

	return nil
}

// ErrAccountChanged is what a renewal answers where the issuer's answer is signed in as another
// account than the store records, or as none.
var ErrAccountChanged = errors.New("hostworkspace: the renewed login is not the store's account")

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

// seedLogin makes the workspace's copy of the engine's login: the login files with every refresh
// token emptied, placed in the engine's folder below dataDir by placeLogin, which follows no path
// the workspace controls. What else the engine keeps in that folder, its configuration and history,
// is the workspace's own and stays. The copy is never written back: a workspace holds no refresh
// token to swap, and the daemon alone renews the store (bot ADR 0069). The caller holds storeMu.
func seedLogin(l *EngineLogin, dataDir, rel string) error {
	recoverStore(l.Store)
	files, err := loginFiles(l.Store, l.Files)
	if err != nil {
		return fmt.Errorf("seed the %s login: %w", l.Path, err)
	}
	strip := tokensOf[l.Harness].strip
	if strip == nil {
		return fmt.Errorf("seed the %s login: the harness has no copy without a refresh token", l.Path)
	}
	stripped := make(map[string][]byte, len(files))
	for name, raw := range files {
		out, err := strip(raw)
		if err != nil {
			return fmt.Errorf("seed the %s login: %w", l.Path, err)
		}
		stripped[name] = out
	}
	if err := placeLogin(dataDir, rel, stripped); err != nil {
		return fmt.Errorf("seed the %s login: %w", l.Path, err)
	}

	return nil
}

// renewLocks holds one lock per store, taken across a renewal so that two renewals of one store do
// not both spend its refresh token. storeMu is not held across the exchange, which may take up to
// the refresher's timeout and would stop every other login operation meanwhile.
var renewLocks sync.Map

func renewLock(store string) *sync.Mutex {
	m, _ := renewLocks.LoadOrStore(store, new(sync.Mutex))

	return m.(*sync.Mutex)
}

// ErrRenewedNotKept is what a renewal answers where the issuer accepted the refresh token, and so may
// have retired it, but the renewed login could not be installed. The renewed files stay beside the
// store and the next renewal installs them; the owner signs in again where that fails too.
var ErrRenewedNotKept = errors.New("hostworkspace: the renewed login could not be installed")

// renewStore renews the store's access tokens through the issuer where they end soon and replaces
// the store with the answer, only where the answer is signed in as the account the import recorded.
// A refused answer leaves the store as it was; a store that changed meanwhile, by an import, is left
// as the import made it. A renewed login that cannot be installed is kept beside the store
// (ErrRenewedNotKept). It answers whether the store changed. It logs nothing and the errors it
// answers carry no token. The caller does not hold storeMu: renewStore takes it for the reads and
// the swap and not for the exchange.
func renewStore(ctx context.Context, r *refresher, l *EngineLogin) (bool, error) {
	mu := renewLock(l.Store)
	mu.Lock()
	defer mu.Unlock()

	storeMu.Lock()
	adoptRenewed(l)
	recoverStore(l.Store)
	files, err := loginFiles(l.Store, l.Files)
	recorded, accErr := os.ReadFile(filepath.Join(l.Store, accountFile))
	storeMu.Unlock()
	if err != nil {
		return false, fmt.Errorf("read the store: %w", err)
	}
	before := digestOf(files, l.Files)

	tokens := tokensOf[l.Harness]
	next := make(map[string][]byte, len(files))
	changed := false
	for name, raw := range files {
		out, did, err := tokens.renew(ctx, r, raw)
		if err != nil {
			return false, fmt.Errorf("renew the %s login: %w", l.Harness, err)
		}
		next[name], changed = out, changed || did
	}
	if !changed {
		return false, nil
	}
	if accErr != nil || len(recorded) == 0 {
		return false, fmt.Errorf("the store records no account: %w", ErrAccountChanged)
	}

	storeMu.Lock()
	defer storeMu.Unlock()
	recoverStore(l.Store)
	now, err := loginFiles(l.Store, l.Files)
	if err != nil || digestOf(now, l.Files) != before {
		// An import replaced the login while the issuer was asked: its tokens are not the ones renewed.
		return false, nil
	}
	staged := renewedOf(l)
	if err := os.RemoveAll(staged); err != nil {
		return false, fmt.Errorf("%w: %w", ErrRenewedNotKept, err)
	}
	if err := writeLoginDir(staged, next); err != nil {
		_ = os.RemoveAll(staged)
		return false, fmt.Errorf("%w: %w", ErrRenewedNotKept, err)
	}
	// The issuer's answer must name the account the owner's own login did: a refresh token that was
	// swapped for another account's comes back as that account's tokens, and is refused here.
	got, err := l.Account(staged)
	if err != nil || got != string(recorded) {
		_ = os.RemoveAll(staged)
		return false, ErrAccountChanged
	}
	if err := os.WriteFile(filepath.Join(staged, accountFile), recorded, 0o600); err != nil {
		return false, fmt.Errorf("%w: %w", ErrRenewedNotKept, err)
	}
	if err := swapStore(l.Store, staged); err != nil {
		return false, fmt.Errorf("%w: %w", ErrRenewedNotKept, err)
	}

	return true, nil
}

// renewedOf is where a renewed login is staged beside its store.
func renewedOf(l *EngineLogin) string { return l.Store + ".renew" }

// adoptRenewed installs a renewed login a renewal left beside the store, where it is signed in as the
// account the store records, and removes it where it is not. The caller holds storeMu.
func adoptRenewed(l *EngineLogin) {
	staged := renewedOf(l)
	if _, err := os.Lstat(staged); err != nil {
		return
	}
	recoverStore(l.Store)
	recorded, err := os.ReadFile(filepath.Join(l.Store, accountFile))
	got, aerr := l.Account(staged)
	if err != nil || aerr != nil || len(recorded) == 0 || got != string(recorded) {
		_ = os.RemoveAll(staged)
		return
	}
	if err := os.WriteFile(filepath.Join(staged, accountFile), recorded, 0o600); err != nil {
		return
	}
	if err := swapStore(l.Store, staged); err != nil {
		return
	}
}

// RefreshLogin renews the place's login for harness in its store under storeDir where its access
// tokens end soon, and answers whether it did. The daemon is the one holder of a refresh token
// (bot ADR 0069).
func RefreshLogin(ctx context.Context, harness, storeDir string) (bool, error) {
	l, err := loginOf(harness, storeDir)
	if err != nil {
		return false, err
	}
	storeMu.Lock()
	recoverStore(l.Store)
	_, err = os.Lstat(l.Store)
	storeMu.Unlock()
	if errors.Is(err, fs.ErrNotExist) {
		return false, ErrNoLogin
	}

	return renewStore(ctx, defaultRefresher, l)
}

// loginOf is the login of an engine whose store is under storeDir.
func loginOf(harness, storeDir string) (*EngineLogin, error) {
	where, ok := EnginePath[harness]
	if !ok {
		return nil, fmt.Errorf("hostworkspace: %q is not an engine whose login location is known", harness)
	}
	l := &EngineLogin{Harness: harness, Store: filepath.Join(storeDir, harness), Path: where.Path, Files: where.Files, Account: where.Account}

	return l, l.valid()
}

// ImportLogin makes the place's login for the harness from the login files the owner's own engine
// command left in from, in the store folder named for the harness under storeDir. Only the login
// files are read. It refuses a harness that is not an engine with a known login, a link, and a
// folder the engine's account reader finds no provable account in. The store it replaces is
// replaced whole.
func ImportLogin(harness, from, storeDir string) error {
	if !filepath.IsAbs(storeDir) || filepath.Clean(storeDir) != storeDir {
		return fmt.Errorf("hostworkspace: login folder %q is not a clean absolute path", storeDir)
	}

	return importTo(harness, from, filepath.Join(storeDir, harness))
}

// importTo is ImportLogin into the store folder itself.
func importTo(harness, from, store string) error {
	where, ok := EnginePath[harness]
	if !ok {
		return fmt.Errorf("hostworkspace: %q is not an engine whose login location is known", harness)
	}
	files, err := loginFiles(from, where.Files)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(store), 0o700); err != nil {
		return err
	}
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
// engine's login files at the engine's path below home, seeded from the store without a refresh
// token (bot ADR 0069). The daemon's own verification of an engine's login works on a copy as a
// workspace does, so no run holds the store itself.
type LoginCopy struct {
	login *EngineLogin
	home  string
}

// NewLoginCopy seeds a copy of harness's login from storeDir into home, which is a folder the caller
// made.
func NewLoginCopy(harness, storeDir, home string) (*LoginCopy, error) {
	login, err := loginOf(harness, storeDir)
	if err != nil {
		return nil, err
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	if err := seedLogin(login, home, login.Path); err != nil {
		return nil, err
	}

	return &LoginCopy{login: login, home: home}, nil
}

// Dir is the folder of the copy's login files.
func (c *LoginCopy) Dir() string { return filepath.Join(c.home, c.login.Path) }

// ImportLoginFrom is ImportLogin under the stores' lock, for the daemon's own sign-in.
func ImportLoginFrom(harness, from, storeDir string) error {
	storeMu.Lock()
	defer storeMu.Unlock()

	return ImportLogin(harness, from, storeDir)
}

// ImportAccount makes one account of the harness, the folder id of accountsDir, from the login files
// in from, under the stores' lock and the checks of ImportLogin (bot ADR 0070). The id is a base
// name.
func ImportAccount(harness, from, accountsDir, id string) error {
	if harness == ClaudeHarness {
		return importClaudeAccount(from, accountsDir, id)
	}
	if !filepath.IsAbs(accountsDir) || filepath.Clean(accountsDir) != accountsDir {
		return fmt.Errorf("hostworkspace: accounts folder %q is not a clean absolute path", accountsDir)
	}
	if id == "" || id != filepath.Base(id) || strings.HasPrefix(id, ".") {
		return fmt.Errorf("hostworkspace: account %q is not a base name", id)
	}
	storeMu.Lock()
	defer storeMu.Unlock()

	return importTo(harness, from, filepath.Join(accountsDir, id))
}

// AccountOf is whose login the folder of login files holds, as the import would record it: the
// account reader's answer for the engine, and an error where the folder holds none it can prove.
func AccountOf(harness, dir string) (string, error) {
	if harness == ClaudeHarness {
		return ClaudeAccount(dir)
	}
	where, ok := EnginePath[harness]
	if !ok {
		return "", fmt.Errorf("hostworkspace: %q is not an engine whose login location is known", harness)
	}
	if _, err := loginFiles(dir, where.Files); err != nil {
		return "", err
	}

	return where.Account(dir)
}

// importClaudeAccount is ImportAccount for the Claude token (bot ADR 0073).
func importClaudeAccount(from, accountsDir, id string) error {
	if !filepath.IsAbs(accountsDir) || filepath.Clean(accountsDir) != accountsDir {
		return fmt.Errorf("hostworkspace: accounts folder %q is not a clean absolute path", accountsDir)
	}
	if id == "" || id != filepath.Base(id) || strings.Contains(id, ".") {
		return fmt.Errorf("hostworkspace: account %q is not a base name", id)
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	recoverStore(filepath.Join(accountsDir, id))

	return importClaudeTo(from, filepath.Join(accountsDir, id))
}
