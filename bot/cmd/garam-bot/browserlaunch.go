package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/browserpin"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/screen"
	"github.com/garamsh/garam/bot/pkg/trash"
)

// browserLauncher starts the pinned browser of a Bot's browser target in a sandbox of the host
// sandbox's own kind (bot ADR 0106 decisions 2 and 4): its profile and downloads are folders of the
// Bot's, its hosts are the target's, and its pipe is what the screen tools drive.
type browserLauncher struct {
	cfg daemonConfig
	// pin holds the build; it is nil until the pin is read, and where no pin is read.
	pin atomic.Pointer[browserpin.Manager]
	// running counts the browsers running each version of the build.
	mu      sync.Mutex
	running map[string]int
}

// hold answers the build browser names and counts a browser running it until release, so the build
// is not pruned meanwhile. A newer pin cannot take the build between the two.
func (l *browserLauncher) hold(browser func() (string, string, error)) (build string, release func(), err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	build, version, err := browser()
	if err != nil {
		return "", nil, err
	}
	if l.running == nil {
		l.running = map[string]int{}
	}
	l.running[version]++
	return build, sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.running[version]--; l.running[version] == 0 {
			delete(l.running, version)
		}
	}), nil
}

// InUse reports whether a browser runs the build of version.
func (l *browserLauncher) InUse(version string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.running[version] > 0
}

func newBrowserLauncher(cfg daemonConfig) *browserLauncher { return &browserLauncher{cfg: cfg} }

// browserLabel is what a browser in a runner of its own is known by to the next daemon: the Bot it is of and
// the build it runs.
type browserLabel struct {
	browserOwner
	Build string `json:"build"`
}

// runs is the version that a browser started now is run by, and that version's program where it is another than
// this one (launched.runs).
func (l *browserLauncher) runs() (of, program string) {
	if before, dir := l.cfg.launched.runs(); before != "" && l.cfg.sandbox.runnerUnit != "" {
		return before, filepath.Join(dir, "garam-bot")
	}
	return version, ""
}

// runners are the browsers' own runners, nil where a browser is the daemon's child and ends with it.
func (l *browserLauncher) runners(sandbox *hostworkspace.Sandbox) *hostworkspace.BrowserRunners {
	start := runnerStarter(l.cfg.sandbox.runnerUnit)
	if start == nil {
		return nil
	}
	if limits := l.cfg.sandbox.limits; limits != nil {
		start = limitedStart(start, limits.holdBrowser, l.cfg.sandbox.limitsRequired, l.cfg.options.Logger)
	}
	of, _ := l.runs()
	return &hostworkspace.BrowserRunners{Sandbox: sandbox, Dir: l.cfg.sandbox.runnersDir, Start: start, Version: of}
}

// heldTarget is a browser target whose browser runs on without the daemon.
type heldTarget struct {
	*screen.Browser
	turnHeld
	held *hostworkspace.HeldBrowser
	// outdated reports whether another build or version of the program would run a browser started now.
	outdated func() bool
	// staysOn is asked as the daemon stops whether the next one takes the browser over.
	staysOn func() bool
}

// Close ends the browser, and the hold of a person at it with it.
func (t heldTarget) Close() error {
	return errors.Join(t.HandedTo(time.Time{}), t.Browser.Close())
}

// DrivenBy has the browser go by the turn that drives it (SCREEN-13). One an earlier program runs is no chat's
// to drive.
func (t heldTarget) DrivenBy(turn screen.Turn) error {
	if t.turnOf(turn.UID) != t.turns && !t.held.Follows() {
		return hostworkspace.ErrBrowserUpdating
	}

	return t.turnHeld.DrivenBy(turn)
}

// localTarget is a browser target whose browser the daemon runs itself.
type localTarget struct {
	*screen.Browser
	turnHeld
}

// Close ends the browser, and the hold of a person at it with it.
func (t localTarget) Close() error {
	return errors.Join(t.HandedTo(time.Time{}), t.Browser.Close())
}

// The daemon's browsers are held to their turn: one that did not satisfy these would show and open anything.
var (
	_ screen.Driven  = heldTarget{}
	_ screen.Driven  = localTarget{}
	_ screen.Showing = heldTarget{}
	_ screen.Handed  = heldTarget{}
	_ screen.Showing = localTarget{}
	_ screen.Handed  = localTarget{}
)

// turnHeld holds a browser target to its Bot's turn folder (MSG-20).
type turnHeld struct {
	// turns is the browser's own turn folder, and state the provider's state folder that holds every Bot's.
	turns, state string
}

// turnOf is the turn folder of the Bot uid.
func (t turnHeld) turnOf(uid string) string { return hostworkspace.TurnDir(t.state, uid) }

// DrivenBy has the browser's connections to GitHub, and what it shows of GitHub, go by the turn that drives it.
func (t turnHeld) DrivenBy(turn screen.Turn) error {
	return hostworkspace.DriveBrowser(t.turns, t.turnOf(turn.UID), turn.Task)
}

// HandedTo has the browser's proxy let a person who holds it open GitHub.
func (t turnHeld) HandedTo(until time.Time) error { return hostworkspace.HoldForPerson(t.turns, until) }

// Shows holds what the browser shows the Bot of GitHub to the Bot's task.
func (t turnHeld) Shows(host string) error { return hostworkspace.ShowBrowser(t.turns, host) }

func (t heldTarget) Keep(note json.RawMessage) error { return t.held.Keep(note) }

func (t heldTarget) Outdated() bool { return t.outdated() }

func (t heldTarget) Leave() {
	if !t.staysOn() {
		_ = t.Close()
		return
	}
	t.held.Leave()
}

// turnHeld holds a target to the browser's turn folder turns.
func (l *browserLauncher) turnHeld(turns string) turnHeld {
	return turnHeld{turns: turns, state: filepath.Join(l.cfg.options.StateDir, hostProvider)}
}

// target is the browser held as a target, driven through pipe's client. The build stays until it ended.
func (l *browserLauncher) target(held *hostworkspace.HeldBrowser, client *screen.Browser, build string) browserTarget {
	return heldTarget{Browser: client, turnHeld: l.turnHeld(held.Turns()), held: held, staysOn: func() bool { return staysOn(l.cfg.sandbox.daemonUnitFile) }, outdated: func() bool {
		if of, _ := l.runs(); held.Version() != of {
			return true
		}
		pin := l.pin.Load()
		if pin == nil {
			return false
		}
		_, newest, err := pin.Browser()
		return err == nil && newest != build
	}}
}

// Running holds the browsers whose runners ran on since the daemon before, and counts their builds as run.
func (l *browserLauncher) Running(ctx context.Context) []daemon.RunningScreen {
	runners := l.runners(nil)
	if runners == nil {
		return nil
	}
	found, err := runners.Running(ctx)
	if err != nil {
		l.cfg.options.Logger.Warn("a browser that ran on cannot be taken over", "error", err)
	}
	var running []daemon.RunningScreen
	for _, held := range found {
		// One of a program before turns holds none: the Bot's next call starts another.
		if held.Turns() == "" {
			_ = held.Close()
			continue
		}
		var label browserLabel
		_ = json.Unmarshal(held.Label(), &label) // one that does not read names no Bot
		_, release, _ := l.hold(func() (string, string, error) { return "", label.Build, nil })
		go func() {
			<-held.Done()
			release()
		}()
		running = append(running, daemon.RunningScreen{
			Bot: label.Bot, UID: label.UID, Hosts: held.Hosts(), Note: held.Note(),
			End: func() { _ = held.Close() },
			Take: func(ctx context.Context) (screen.Target, error) {
				ctx, cancel := context.WithTimeout(ctx, takeBrowserWithin)
				defer cancel()
				if err := held.Attach(ctx); err != nil {
					return nil, errors.Join(err, held.Close())
				}
				client, err := screen.AdoptBrowser(ctx, held, held.Hosts())
				if err != nil {
					return nil, errors.Join(err, held.Close())
				}
				return l.target(held, client, label.Build), nil
			},
		})
	}
	return running
}

// takeBrowserWithin is how long a browser that ran on has to answer the daemon that takes it over.
const takeBrowserWithin = 10 * time.Second

// Launch starts the browser for bot, which reaches hosts and no others.
func (l *browserLauncher) Launch(ctx context.Context, bot, uid string, hosts []string) (screen.Target, error) {
	return l.launch(ctx, bot, uid, hosts)
}

// browserTarget is what every browser this launcher starts is: one held to its Bot's turn.
type browserTarget interface {
	screen.Target
	screen.Handed
	screen.Showing
}

func (l *browserLauncher) launch(ctx context.Context, bot, uid string, hosts []string) (browserTarget, error) {
	pin := l.pin.Load()
	if pin == nil {
		return nil, errors.New("the browser target has no browser: no pin is read on this PC")
	}
	var pinned string
	build, release, err := l.hold(func() (path, name string, err error) {
		path, name, err = pin.Browser()
		pinned = name
		return path, name, err
	})
	if err != nil {
		return nil, fmt.Errorf("the browser target has no browser: %w", err)
	}
	started := false
	defer func() {
		if !started {
			release()
		}
	}()
	_, helper := l.runs()
	sandbox, err := hostworkspace.NewSandbox(hostworkspace.SandboxConfig{Bwrap: l.cfg.sandbox.bwrap, Helper: helper, HelperArgs: []string{guestCommand}})
	if err != nil {
		return nil, err
	}
	own := l.own(uid)
	spec := hostworkspace.BrowserSpec{Executable: build, Profile: filepath.Join(own, "profile"), Downloads: filepath.Join(own, "downloads"), Hosts: hosts,
		// Its connections to GitHub are held to the Bot's turn, as its workspaces' are.
		Turns: l.turnHeld("").turnOf(uid)}
	for _, d := range []string{spec.Profile, spec.Downloads} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	// A hold of a browser before this one is not one of this.
	if err := hostworkspace.HoldForPerson(spec.Turns, time.Time{}); err != nil {
		return nil, err
	}
	// Nor is what drove it.
	if err := hostworkspace.DriveBrowser(spec.Turns, spec.Turns, ""); err != nil {
		return nil, err
	}
	if err := recordOwner(own, bot, uid); err != nil {
		return nil, err
	}
	if runners := l.runners(sandbox); runners != nil {
		label, err := json.Marshal(browserLabel{browserOwner: browserOwner{Bot: bot, UID: uid}, Build: pinned})
		if err != nil {
			return nil, err
		}
		held, err := runners.StartBrowser(ctx, digest(uid), spec, label)
		if err != nil {
			return nil, err
		}
		started = true
		go func() {
			<-held.Done()
			release()
		}()
		client, err := screen.NewBrowser(ctx, held, hosts)
		if err != nil {
			return nil, errors.Join(err, held.Close())
		}
		return l.target(held, client, pinned), nil
	}
	if err := os.MkdirAll(l.cfg.sandbox.runtimeDir, 0o700); err != nil {
		return nil, err
	}
	spec.RuntimeDir = l.cfg.sandbox.runtimeDir
	browser, err := sandbox.StartBrowser(spec)
	if err != nil {
		return nil, err
	}
	started = true
	go func() {
		<-browser.Done()
		release()
	}()
	target, err := screen.NewBrowser(ctx, browser, hosts)
	if err != nil {
		return nil, errors.Join(err, browser.Close())
	}

	return localTarget{Browser: target, turnHeld: l.turnHeld(spec.Turns)}, nil
}

// ownerFile names, in a browser folder, the Bot it is of. No sandbox is shown it.
const ownerFile = "owner.json"

// browserOwner is what ownerFile holds.
type browserOwner struct {
	Bot string `json:"bot"`
	UID string `json:"uid"`
}

func recordOwner(dir, bot, uid string) error {
	encoded, err := json.Marshal(browserOwner{Bot: bot, UID: uid})
	if err != nil {
		return err
	}
	return writeWhole(filepath.Join(dir, ownerFile), encoded)
}

// writeWhole writes path so that a daemon ended part way leaves what was there, or all of content.
func writeWhole(path string, content []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

// adoptedFile marks, beside the browser folders, that those named after a Bot's name were taken over.
const adoptedFile = "bots-by-identity"

// Adopt gives each Bot of identities, its name to its identity, the browser folder that releases
// through 0.36 named after its name, so its sign-ins stay. It does so once: a Bot made later under
// the name of a deleted one is given nothing of it. It runs before any Bot can be made, and one cut
// short goes on where it was.
func (l *browserLauncher) Adopt(identities map[string]string) error {
	if l.cfg.browser.dir == "" {
		return nil
	}
	mark := filepath.Join(l.cfg.browser.dir, adoptedFile)
	if _, err := os.Lstat(mark); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for bot, uid := range identities {
		named, own := l.own(bot), l.own(uid)
		if info, err := os.Lstat(named); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
			continue
		} else if err != nil {
			return err
		}
		if _, err := os.Lstat(own); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := recordOwner(named, bot, uid); err != nil {
			return err
		}
		if err := os.Rename(named, own); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(l.cfg.browser.dir, 0o700); err != nil {
		return err
	}
	return writeWhole(mark, nil)
}

// digest names a folder by what may be no path.
func digest(of string) string {
	sum := sha256.Sum256([]byte(of))
	return hex.EncodeToString(sum[:])[:16]
}

// own is the folder of the Bot of identity uid, the same for each of its starts, so its profile, and a
// sign-in made in it, stay. A Bot later given its name has another.
func (l *browserLauncher) own(uid string) string {
	return filepath.Join(l.cfg.browser.dir, "bots", digest(uid))
}

// Clear empties the Bot's profile: its cookies, its sign-ins and what its pages stored (SCREEN-7). Its
// downloads stay, as they are files the Bot was given and not what a page remembers. The browser is
// closed before, which the screen manager does.
func (l *browserLauncher) Clear(_ context.Context, bot, uid string) error {
	own := l.own(uid)
	profile := filepath.Join(own, "profile")
	if err := os.RemoveAll(profile); err != nil {
		return fmt.Errorf("empty the Bot's browser profile: %w", err)
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return err
	}

	return recordOwner(own, bot, uid)
}

// browserPrefix starts the name a browser folder has among the Bots' folders, which no workspace's
// does.
const browserPrefix = "browser/"

// folder is the path of the browser folder name.
func (l *browserLauncher) folder(name workspace.Name) string {
	return filepath.Join(l.cfg.browser.dir, "bots", strings.TrimPrefix(string(name), browserPrefix))
}

// Folders lists the Bots' browser folders. One that records no owner, as one made before owners were
// recorded, is no identity's, and is named after the one of names that had it.
func (l *browserLauncher) Folders(_ context.Context, names []string) ([]hostworkspace.Folder, error) {
	if l.cfg.browser.dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(filepath.Join(l.cfg.browser.dir, "bots"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var folders []hostworkspace.Folder
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := workspace.Name(browserPrefix + e.Name())
		var owner browserOwner
		encoded, err := os.ReadFile(filepath.Join(l.folder(name), ownerFile))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if err != nil || json.Unmarshal(encoded, &owner) != nil || owner.Bot == "" || owner.UID == "" {
			owner = browserOwner{Bot: "browser-" + e.Name(), UID: string(name)}
			if i := slices.IndexFunc(names, func(n string) bool { return digest(n) == e.Name() }); i >= 0 {
				owner.Bot = names[i]
			}
		}
		folders = append(folders, hostworkspace.Folder{Name: name, Bot: owner.Bot, UID: owner.UID, Path: l.folder(name)})
	}

	return folders, nil
}

// Holds reports, as hostworkspace.ErrMounted, that something is mounted inside the browser folder.
func (l *browserLauncher) Holds(name workspace.Name) error {
	return hostworkspace.Mounted(l.folder(name))
}

// Size is what the browser saved, which is what a removal keeps.
func (l *browserLauncher) Size(ctx context.Context, name workspace.Name) (int64, error) {
	return hostworkspace.SizeOf(ctx, filepath.Join(l.folder(name), "downloads"))
}

// Removable reports, as trash.ErrUnavailable, that what the browser saved cannot go to the trash.
func (l *browserLauncher) Removable(name workspace.Name) error {
	downloads := filepath.Join(l.folder(name), "downloads")
	saved, err := os.ReadDir(downloads)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(saved) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return trash.Available(downloads)
}

// RemoveFolder removes the browser folder. What the browser saved goes to the trash unless r is
// permanent; the profile never does.
func (l *browserLauncher) RemoveFolder(_ context.Context, name workspace.Name, r hostworkspace.Removal) error {
	own := l.folder(name)
	if err := hostworkspace.Mounted(own); err != nil {
		return err
	}
	var owner browserOwner
	if encoded, err := os.ReadFile(filepath.Join(own, ownerFile)); err == nil {
		// One that does not read names no Bot.
		_ = json.Unmarshal(encoded, &owner)
	}
	if err := os.RemoveAll(filepath.Join(own, "profile")); err != nil {
		return fmt.Errorf("remove the Bot's browser profile: %w", err)
	}
	downloads := filepath.Join(own, "downloads")
	// The name says in the trash whose the files were.
	named := filepath.Join(own, "bot-"+cmp.Or(owner.Bot, filepath.Base(own))+"-downloads")
	if !r.Permanent {
		saved, err := os.ReadDir(downloads)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if len(saved) > 0 {
			if err := os.Rename(downloads, named); err != nil {
				return err
			}
		}
		// A move that failed before is taken up again here.
		if _, err := os.Lstat(named); err == nil {
			if err := trash.Move(named, time.Now()); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(own)
}
