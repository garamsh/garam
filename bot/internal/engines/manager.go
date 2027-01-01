package engines

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"

	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

// The reasons a download fails, as a person is told them.
const (
	// ReasonNetwork is a file that could not be fetched.
	ReasonNetwork = "network"
	// ReasonNoSpace is a disk with no room for the engine.
	ReasonNoSpace = "noSpace"
	// ReasonUnverified is a file that is not the one the list names.
	ReasonUnverified = "unverified"
	// ReasonFailed is anything else.
	ReasonFailed = "failed"
)

// ErrNoEngine is an engine the list does not name for this PC.
var ErrNoEngine = errors.New("garam fetches no such engine for this PC")

// Reason says which of the reasons err is.
func Reason(err error) string {
	switch {
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return ReasonNoSpace
	case errors.Is(err, pinfetch.ErrUnverified):
		return ReasonUnverified
	case errors.Is(err, pinfetch.ErrFetch):
		return ReasonNetwork
	}
	return ReasonFailed
}

// Options are what a Manager needs.
type Options struct {
	// Dir is the folder the engines are under, each version in
	// <engine>/<version>. The daemon's own account alone writes it.
	Dir string
	// List is what may be fetched.
	List List
	// Arch is the GOARCH whose files are fetched.
	Arch string
	// Client fetches; nil is a client with no limit on a transfer's time,
	// which the caller's context ends.
	Client *http.Client
	// InUse answers whether a Bot is running the version of an engine, so
	// that it is left where it is; nil is none.
	InUse func(engine, version string) bool
}

// Manager keeps the engines of one folder.
type Manager struct {
	opts Options
	// mu lets one version be put in place or removed at a time.
	mu sync.Mutex
}

// New returns a Manager.
func New(opts Options) *Manager {
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	return &Manager{opts: opts}
}

// Engines are the engines that can be fetched for this PC.
func (m *Manager) Engines() []Engine {
	return slices.DeleteFunc(slices.Clone(m.opts.List.Engines), func(e Engine) bool {
		return len(e.Platforms[m.opts.Arch]) == 0
	})
}

// Lookup answers the listed engine of that name, or ErrNoEngine.
func (m *Manager) Lookup(name string) (Engine, error) {
	engines := m.Engines()
	i := slices.IndexFunc(engines, func(e Engine) bool { return e.Name == name })
	if i < 0 {
		return Engine{}, fmt.Errorf("%w: %q", ErrNoEngine, name)
	}
	return engines[i], nil
}

// record is the file of a version's folder that says what the folder
// holds, so that a version this program's list no longer names still runs.
const record = ".engine.json"

// Installed is a version of an engine that is on the disk.
type Installed struct {
	Version string
	// Dir is the version's folder, which holds all of it.
	Dir string
	// Programs are its commands, each the file it is.
	Programs map[string]string
}

// Installed answers the version of the engine that runs: the listed one
// where it is there, and else the one there that was put last. A version
// is there only whole, renamed in after every file matched the list.
func (m *Manager) Installed(name string) (Installed, bool) {
	listed, err := m.Lookup(name)
	if err != nil {
		return Installed{}, false
	}
	if found, ok := m.version(name, listed.Version); ok {
		return found, true
	}
	entries, err := os.ReadDir(filepath.Join(m.opts.Dir, name))
	if err != nil {
		return Installed{}, false
	}
	var last Installed
	var when int64
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !versionPattern.MatchString(entry.Name()) {
			continue
		}
		if found, ok := m.version(name, entry.Name()); ok && info.ModTime().UnixNano() >= when {
			last, when = found, info.ModTime().UnixNano()
		}
	}
	return last, last.Version != ""
}

// version reads the folder of one version.
func (m *Manager) version(name, version string) (Installed, bool) {
	dir := filepath.Join(m.opts.Dir, name, version)
	data, err := os.ReadFile(filepath.Join(dir, record)) //nolint:gosec // a folder this Manager made
	if err != nil {
		return Installed{}, false
	}
	var held Engine
	if err := json.Unmarshal(data, &held); err != nil || held.Name != name || held.Version != version {
		return Installed{}, false
	}
	found := Installed{Version: version, Dir: dir, Programs: map[string]string{}}
	for program, path := range held.Programs {
		inside, err := pinfetch.Inside(path)
		if err != nil {
			return Installed{}, false
		}
		file := filepath.Join(dir, filepath.FromSlash(inside))
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			return Installed{}, false
		}
		found.Programs[program] = file
	}
	return found, true
}

// Install fetches the listed version of the engine, once: one already
// there is left as it is. Only a person's asking leads here, or an engine
// they asked for before (Update). It writes into a folder of its own and
// renames it in place after every file matched, so a download that fails
// or is cancelled leaves nothing to run. told is given the bytes fetched
// so far out of the engine's Download.
func (m *Manager) Install(ctx context.Context, name string, told func(int64)) error {
	e, err := m.Lookup(name)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.version(name, e.Version); ok {
		return nil
	}
	dir := filepath.Join(m.opts.Dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("make the engine's folder: %w", err)
	}
	staging, err := os.MkdirTemp(dir, ".unpack-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()
	var before int64
	for _, p := range e.Platforms[m.opts.Arch] {
		err := fetch(ctx, m.opts.Client, dir, staging, p, func(n int64) {
			if told != nil {
				told(before + n)
			}
		})
		if err != nil {
			return fmt.Errorf("fetch %s %s: %w", name, e.Version, err)
		}
		before += p.Size
	}
	if err := seal(staging, e); err != nil {
		return err
	}
	return pinfetch.Place(dir, staging, filepath.Join(dir, e.Version))
}

// seal makes each program of e executable and writes the folder's record.
func seal(staging string, e Engine) error {
	for program, path := range e.Programs {
		file := filepath.Join(staging, filepath.FromSlash(path))
		if info, err := os.Lstat(file); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: the files hold no %s", pinfetch.ErrUnverified, program)
		}
		if err := os.Chmod(file, 0o700); err != nil {
			return err
		}
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(staging, record), data, 0o600)
}

// Update fetches the listed version of each engine that has another on
// the disk: a person asked for the engine once, and a later release of
// garam brings its later version. An engine never asked for is not
// fetched, and one whose new version cannot be had keeps the old.
func (m *Manager) Update(ctx context.Context) error {
	var errs []error
	for _, e := range m.Engines() {
		held, ok := m.Installed(e.Name)
		if !ok || held.Version == e.Version {
			continue
		}
		if err := m.Install(ctx, e.Name, nil); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Prune removes the versions of each engine that no longer run: every
// one but that of Installed and those a Bot is running.
func (m *Manager) Prune() error {
	var errs []error
	for _, e := range m.Engines() {
		held, ok := m.Installed(e.Name)
		if !ok {
			continue
		}
		m.mu.Lock()
		err := pinfetch.Prune(filepath.Join(m.opts.Dir, e.Name), versionPattern.MatchString, func(version string) bool {
			return version == held.Version || m.opts.InUse != nil && m.opts.InUse(e.Name, version)
		})
		m.mu.Unlock()
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
