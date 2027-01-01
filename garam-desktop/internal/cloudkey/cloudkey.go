// Package cloudkey has the key of the Bedrock or Vertex AI the owner runs
// Claude Code on: the one their settings hold, or one it makes with what
// their sign-in to the cloud left on this PC. It keeps a key in memory
// alone.
package cloudkey

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrSignIn is a cloud the owner is signed in to no more, or has not
	// signed in to.
	ErrSignIn = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.sign_in",
		"sign in to the cloud again with its own tool", nil)
	// ErrNoRefresh is settings that name no command to sign in with.
	ErrNoRefresh = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.no_refresh",
		"Claude Code's settings name no command that signs in to the cloud", nil)
)

const (
	// mintLimit bounds what making a key asks of the cloud.
	mintLimit = 20 * time.Second
	// signInLimit bounds a sign-in, in which the owner's browser opens.
	signInLimit = 5 * time.Minute
	// ahead is how long before a key ends another is made.
	ahead = 10 * time.Minute
)

// Keys are the keys of the cloud the settings in home name.
type Keys struct {
	home func() (string, error)
	now  func() time.Time

	// making has one key made at a time, and signing one sign-in run.
	making, signing sync.Mutex

	mu    sync.Mutex
	of    source
	key   string
	until time.Time
	// dropped counts the drops, so that a key asked for before one is
	// not kept after it.
	dropped int
}

// source is what a key is made for.
type source struct {
	kind                                  claudesettings.Kind
	region, project, profile, credentials string
}

func sourceOf(c claudesettings.Cloud) source {
	return source{kind: c.Kind, region: c.Region, project: c.Project, profile: c.Profile, credentials: c.Credentials}
}

// New returns the keys of the settings in home.
func New(home func() (string, error), now func() time.Time) *Keys { return &Keys{home: home, now: now} }

// Read answers the cloud the settings switch on now, nil where they switch
// none on. Its Key is empty where one has to be made and where it cannot
// be used. It asks the cloud nothing.
func (k *Keys) Read() (*claudesettings.Cloud, error) {
	dir, err := k.home()
	if err != nil {
		return nil, err
	}
	found, err := claudesettings.ReadCloud(dir)
	if err != nil || !toMake(found) {
		return found, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.of == sourceOf(*found) && k.now().Before(k.until) {
		found.Key = k.key
	}
	return found, nil
}

// toMake reports whether c's key is one this package makes.
func toMake(c *claudesettings.Cloud) bool { return c != nil && c.Unusable == nil && c.Key == "" }

// Drop forgets the key made, and any being made now.
func (k *Keys) Drop() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.of, k.key, k.until = source{}, "", time.Time{}
	k.dropped++
}

// Renew makes a key of the cloud the settings switch on where they hold
// none and the one made last ends soon.
func (k *Keys) Renew(ctx context.Context) error {
	k.making.Lock()
	defer k.making.Unlock()
	dir, err := k.home()
	if err != nil {
		return err
	}
	found, err := claudesettings.ReadCloud(dir)
	if err != nil || !toMake(found) {
		return err
	}
	of := sourceOf(*found)
	k.mu.Lock()
	dropped := k.dropped
	good := k.of == of && k.now().Add(ahead).Before(k.until)
	k.mu.Unlock()
	if good {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, mintLimit)
	defer cancel()
	key, until, err := mint(ctx, dir, *found, k.now())
	if err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.dropped == dropped {
		k.of, k.key, k.until = of, key, until
	}
	return nil
}

// SignIn runs the command the settings name now for a sign-in, as they
// have it, outside any sandbox. Only the owner's press calls it: nothing a
// bot sends reaches it, and it takes nothing.
func (k *Keys) SignIn(ctx context.Context) error {
	if !k.signing.TryLock() {
		return nil
	}
	defer k.signing.Unlock()
	dir, err := k.home()
	if err != nil {
		return err
	}
	found, err := claudesettings.ReadCloud(dir)
	if err != nil {
		return err
	}
	if found == nil || found.Refresh == "" {
		return ErrNoRefresh
	}
	ctx, cancel := context.WithTimeout(ctx, signInLimit)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", found.Refresh) //nolint:gosec // the owner's own, by their press
	command.Dir = dir
	command.Env = append(os.Environ(), "PATH="+toolPath(os.Getenv("PATH"), dir))
	// What it prints may hold a credential, so nobody reads it.
	if command.Run() != nil {
		return ErrSignIn
	}
	return k.Renew(ctx)
}

// toolPath is path with the folders a cloud's tool is installed in after
// it: an app opened from a menu, on macOS above all, has none of them.
func toolPath(path, home string) string {
	return strings.Join([]string{path, "/opt/homebrew/bin", "/usr/local/bin",
		filepath.Join(home, ".local", "bin"), filepath.Join(home, "google-cloud-sdk", "bin")},
		string(os.PathListSeparator))
}
