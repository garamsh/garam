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
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/pkg/pinfetch"
)

// The reasons a download fails, as a person is told them.
const (
	// ReasonNetwork is a file that could not be fetched.
	ReasonNetwork = "network"
	// ReasonRefused is a file its address answered with no file for.
	ReasonRefused = "refused"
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
	case errors.Is(err, pinfetch.ErrRefused):
		return ReasonRefused
	case errors.Is(err, pinfetch.ErrFetch):
		return ReasonNetwork
	}
	return ReasonFailed
}

// Options are what a Manager needs.
type Options struct {
	// Dir is the folder the engines are under, each one in
	// <engine>/<version>-<digest of its files>. The daemon's own account
	// alone writes it.
	Dir string
	// List is what may be fetched.
	List List
	// Arch is the GOARCH whose files are fetched.
	Arch string
	// Client fetches; nil is a client with no limit on a transfer's time,
	// which the caller's context ends. It follows no redirect that leaves
	// https.
	Client *http.Client
	// Grace is how long after its path was handed out a folder is kept
	// whether or not anything is said to use it, which covers a start that
	// has its paths and runs nothing yet. Zero is ten minutes.
	Grace time.Duration
}

// Manager keeps the engines of one folder.
type Manager struct {
	opts Options
	// locks holds a channel of one slot for each engine's name: its holder
	// alone puts a folder of that engine in place or removes one.
	locks sync.Map
	// handing is held while a program's path is handed out and while
	// folders are removed, so that neither comes between the other's look
	// and its act.
	handing sync.Mutex
	// handed is when a path was last handed out of each folder.
	handed map[string]time.Time
}

// New returns a Manager.
func New(opts Options) *Manager {
	var client http.Client
	if opts.Client != nil {
		client = *opts.Client
	}
	client.CheckRedirect = pinfetch.HTTPSOnly
	if opts.Grace == 0 {
		opts.Grace = 10 * time.Minute
	}
	opts.Client = &client
	return &Manager{opts: opts, handed: map[string]time.Time{}}
}

// lock waits for the engine's lock until ctx ends, and answers what
// releases it.
func (m *Manager) lock(ctx context.Context, name string) (func(), error) {
	slot, _ := m.locks.LoadOrStore(name, make(chan struct{}, 1))
	held, _ := slot.(chan struct{})
	select {
	case held <- struct{}{}:
		return func() { <-held }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Arch is the GOARCH whose files are fetched.
func (m *Manager) Arch() string { return m.opts.Arch }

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
// A later release reads the records of earlier ones: it takes what they say
// and computes no folder's name from them, so that a member its list gains,
// loses or renames leaves what is on the disk there.
const record = ".engine.json"

// held is what record says: the engine as it was listed, and the bytes of
// each of its programs, by which a file cut short is told.
type held struct {
	Engine
	Sizes map[string]int64 `json:"sizes"`
	// RunnerSizes are those of the files its scripts are run with, by the
	// program run.
	RunnerSizes map[string]int64 `json:"runnerSizes,omitempty"`
}

// Installed is a version of an engine that is on the disk.
type Installed struct {
	Version string
	// Dir is the version's folder, which holds all of it.
	Dir string
	// Programs are its commands, each the file it is.
	Programs map[string]string
	// RunsWith are the files that run those of its commands that are
	// scripts.
	RunsWith map[string]string
}

// Installed answers the version of the engine that runs: the listed one
// where it is there, and else the one there that was put last. A folder
// is renamed in only after every file matched the list and is on the disk,
// and one with a program that is not the size it was is not counted.
func (m *Manager) Installed(name string) (Installed, bool) {
	listed, err := m.Lookup(name)
	if err != nil {
		return Installed{}, false
	}
	if found, ok := m.listedVersion(listed); ok {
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
		// The listed version's folder has been looked at.
		if err != nil || !folderPattern.MatchString(entry.Name()) || entry.Name() == listed.folder(m.opts.Arch) {
			continue
		}
		if found, ok := m.version(name, entry.Name()); ok && info.ModTime().UnixNano() >= when {
			last, when = found, info.ModTime().UnixNano()
		}
	}
	return last, last.Version != ""
}

// listedVersion reads the folder of the version as listed, which counts only with every program the list
// names, so that one that lacks any is fetched again.
func (m *Manager) listedVersion(listed Engine) (Installed, bool) {
	found, ok := m.version(listed.Name, listed.folder(m.opts.Arch))
	for program := range listed.Programs {
		if found.Programs[program] == "" {
			return Installed{}, false
		}
	}
	return found, ok
}

// version reads one folder of an engine.
func (m *Manager) version(name, folder string) (Installed, bool) {
	dir := filepath.Join(m.opts.Dir, name, folder)
	data, err := os.ReadFile(filepath.Join(dir, record)) //nolint:gosec // a folder this Manager made
	if err != nil {
		return Installed{}, false
	}
	var h held
	if err := json.Unmarshal(data, &h); err != nil || h.Name != name || !folderOf(folder, h.Version) || len(h.Programs) == 0 {
		return Installed{}, false
	}
	programs, ok := files(dir, h.Programs, h.Sizes)
	if !ok {
		return Installed{}, false
	}
	runners, ok := files(dir, h.RunsWith, h.RunnerSizes)
	if !ok {
		return Installed{}, false
	}
	return Installed{Version: h.Version, Dir: dir, Programs: programs, RunsWith: runners}, true
}

// files answers the file in dir of each of paths, and whether all are
// there at the sizes told.
func files(dir string, paths map[string]string, sizes map[string]int64) (map[string]string, bool) {
	found := map[string]string{}
	for program, path := range paths {
		inside, err := pinfetch.Inside(path)
		if err != nil {
			return nil, false
		}
		file := filepath.Join(dir, filepath.FromSlash(inside))
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			return nil, false
		}
		if size, told := sizes[program]; told && info.Size() != size {
			return nil, false
		}
		found[program] = file
	}
	return found, true
}

// folderOf reports whether folder is one of that version's.
func folderOf(folder, version string) bool {
	return folderPattern.MatchString(folder) && folder[:strings.LastIndexByte(folder, '-')] == version
}

// Install fetches the listed version of the engine, once: one already
// there is left as it is. Only a person's asking leads here, or an engine
// they asked for before (Outdated). It writes into a folder of its own and
// renames it in place after every file matched, so a download that fails
// or is cancelled leaves nothing to run. told is given the bytes fetched
// so far out of the engine's Download. It waits for another that holds the
// engine, and gives up either when ctx ends.
func (m *Manager) Install(ctx context.Context, name string, told func(int64)) error {
	e, err := m.Lookup(name)
	if err != nil {
		return err
	}
	unlock, err := m.lock(ctx, name)
	if err != nil {
		return err
	}
	defer unlock()
	dir := filepath.Join(m.opts.Dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("make the engine's folder: %w", err)
	}
	if err := sweep(dir); err != nil {
		return err
	}
	folder := e.folder(m.opts.Arch)
	if _, ok := m.listedVersion(e); ok {
		return nil
	}
	if err := pinfetch.Sync(m.opts.Dir); err != nil {
		return err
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
			if cancelled := ctx.Err(); cancelled != nil {
				err = cancelled
			}
			return fmt.Errorf("fetch %s %s: %w", name, e.Version, err)
		}
		before += p.Size
	}
	if err := seal(staging, e); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fetch %s %s: %w", name, e.Version, err)
	}
	return pinfetch.Place(dir, staging, filepath.Join(dir, folder))
}

// sweep removes what a run that was killed left in an engine's folder.
func sweep(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		for _, prefix := range []string{".unpack-", ".download-", ".old-"} {
			if strings.HasPrefix(entry.Name(), prefix) {
				if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// seal makes each program of e and each file one is run with executable,
// and writes the folder's record.
func seal(staging string, e Engine) error {
	h := held{Engine: e}
	var err error
	if h.Sizes, err = executable(staging, e.Programs); err != nil {
		return err
	}
	if h.RunnerSizes, err = executable(staging, e.RunsWith); err != nil {
		return err
	}
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(staging, record), data, 0o600)
}

// executable makes each file of paths executable and answers their sizes.
func executable(staging string, paths map[string]string) (map[string]int64, error) {
	sizes := map[string]int64{}
	for program, path := range paths {
		file := filepath.Join(staging, filepath.FromSlash(path))
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: the files hold no %s", pinfetch.ErrUnverified, path)
		}
		sizes[program] = info.Size()
		if err := os.Chmod(file, 0o700); err != nil {
			return nil, err
		}
	}
	return sizes, nil
}

// Program answers the file of the program of that name among the engines
// there are, and for one that is a script the file that runs it. Both are
// empty where there is none. It marks the folder as handed out, which Prune
// leaves for the Manager's Grace.
func (m *Manager) Program(program string) (file, runner string) {
	m.handing.Lock()
	defer m.handing.Unlock()
	for _, e := range m.Engines() {
		if _, ok := e.Programs[program]; !ok {
			continue
		}
		if found, ok := m.Installed(e.Name); ok {
			m.handed[found.Dir] = time.Now()
			return found.Programs[program], found.RunsWith[program]
		}
	}
	return "", ""
}

// Outdated are the engines that have on the disk other files than those
// listed: a person asked for each once, and a later release of garam brings
// its later version. An engine never asked for is not among them.
func (m *Manager) Outdated() []string {
	var names []string
	for _, e := range m.Engines() {
		if found, ok := m.Installed(e.Name); ok && filepath.Base(found.Dir) != e.folder(m.opts.Arch) {
			names = append(names, e.Name)
		}
	}
	return names
}

// Prune removes the folders of the engine that no longer run: every one but
// that of Installed, those holding one of used, which are the files the runs
// that go on were given, and those a path was handed out of within Grace. It
// waits for a download of the engine until ctx ends.
func (m *Manager) Prune(ctx context.Context, name string, used []string) error {
	unlock, err := m.lock(ctx, name)
	if err != nil {
		return err
	}
	defer unlock()
	m.handing.Lock()
	defer m.handing.Unlock()
	// Read under the lock: a download that ends meanwhile changes it.
	found, ok := m.Installed(name)
	if !ok {
		return nil
	}
	dir := filepath.Join(m.opts.Dir, name)
	return pinfetch.Prune(dir, folderPattern.MatchString, func(folder string) bool {
		path := filepath.Join(dir, folder)
		return folder == filepath.Base(found.Dir) || time.Since(m.handed[path]) < m.opts.Grace ||
			slices.ContainsFunc(used, func(file string) bool { return strings.HasPrefix(file, path+string(filepath.Separator)) })
	})
}
