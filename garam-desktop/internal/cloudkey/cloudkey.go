// Package cloudkey has the key of the cloud the owner runs Claude Code on:
// the one their settings hold, or one it makes with what their sign-in to
// the cloud left on this PC. It keeps a key in memory alone.
package cloudkey

import (
	"context"
	"os/exec"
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

// Read answers the cloud the settings name now, nil where they name none.
// Its Key is empty where one has to be made. It asks the cloud nothing.
func (k *Keys) Read() (*claudesettings.Cloud, error) {
	dir, err := k.home()
	if err != nil {
		return nil, err
	}
	found, err := claudesettings.Read(dir)
	if err != nil || found == nil || found.Key != "" {
		return found, err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.of == sourceOf(*found) && k.now().Before(k.until) {
		found.Key = k.key
	}
	return found, nil
}

// Renew makes a key of the cloud the settings name where they hold none
// and the one made last ends soon.
func (k *Keys) Renew(ctx context.Context) error {
	k.making.Lock()
	defer k.making.Unlock()
	dir, err := k.home()
	if err != nil {
		return err
	}
	found, err := claudesettings.Read(dir)
	if err != nil || found == nil || found.Key != "" {
		return err
	}
	of := sourceOf(*found)
	k.mu.Lock()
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
	k.of, k.key, k.until = of, key, until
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
	found, err := claudesettings.Read(dir)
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
	// What it prints may hold a credential, so nobody reads it.
	if command.Run() != nil {
		return ErrSignIn
	}
	return k.Renew(ctx)
}
