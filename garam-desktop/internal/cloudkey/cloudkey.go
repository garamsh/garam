// Package cloudkey has the key of the Bedrock or Vertex AI the owner
// runs Claude Code on: the one their settings hold, or one it makes
// with what their sign-in to the cloud left on this PC. It keeps a key
// in memory alone.
//
// Making a key does what the cloud's own tools do with that sign-in: it
// runs the credential_process of the AWS profile, with no press of the
// owner's, and AWS's library may write a renewed SSO token back to its
// cache under the home of this process.
package cloudkey

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/claudesettings"
	"github.com/garamsh/garam/lib/errorx"
)

var (
	// ErrSignIn is a cloud the owner is signed in to no more, or has
	// not signed in to.
	ErrSignIn = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.sign_in",
		"sign in to the cloud again with its own tool", nil)
	// ErrNoRefresh is settings that name no command to sign in with.
	ErrNoRefresh = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.no_refresh",
		"Claude Code's settings name no command that signs in to the cloud", nil)
	// ErrSigningIn is a sign-in asked for while one runs.
	ErrSigningIn = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.signing_in",
		"a sign-in to the cloud is running", nil)
	// ErrByHand is a system the app runs no sign-in command on.
	ErrByHand = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.by_hand",
		"sign in to the cloud with its own tool", nil)
	// ErrUnusable is settings no bot can run on, which the error that
	// wraps it names.
	ErrUnusable = errorx.NewWithCode(errorx.KindFailedPrecondition, "cloud.unusable",
		"Claude Code's settings of the cloud cannot be used", nil)
)

const (
	// mintLimit bounds what making a key asks of the cloud, and a
	// credential_process of it, which Claude Code gives as long.
	mintLimit = time.Minute
	// signInLimit bounds a sign-in, in which the owner's browser opens.
	signInLimit = 5 * time.Minute
	// ahead is how long before a key ends another is made.
	ahead = 10 * time.Minute
)

// Keys are the keys of the cloud the settings in home name.
type Keys struct {
	home func() (string, error)
	now  func() time.Time
	// system is the runtime.GOOS the app runs on, and limit is
	// mintLimit.
	system string
	limit  time.Duration

	// making holds the one that makes a key, and signing is held while
	// a sign-in runs.
	making  chan struct{}
	signing sync.Mutex

	mu    sync.Mutex
	of    source
	key   string
	until time.Time
	// read is the state of the sign-in's files the key was made of.
	read string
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
func New(home func() (string, error), now func() time.Time) *Keys {
	return &Keys{home: home, now: now, system: runtime.GOOS, limit: mintLimit, making: make(chan struct{}, 1)}
}

// Read answers the cloud the settings switch on now, nil where they
// switch none on. Its Key is empty where one has to be made and where
// it cannot be used. It asks the cloud nothing.
func (k *Keys) Read() (*claudesettings.Cloud, error) {
	_, found, err := k.look()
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

// look is the home and the cloud its settings switch on, unusable where
// the file of Google credentials they have the key made of is one the
// app does not take.
func (k *Keys) look() (string, *claudesettings.Cloud, error) {
	dir, err := k.home()
	if err != nil {
		return "", nil, err
	}
	found, err := claudesettings.ReadCloud(dir)
	if err != nil || !toMake(found) || found.Kind != claudesettings.Vertex {
		return dir, found, err
	}
	raw, err := os.ReadFile(k.googleFile(dir, found.Credentials))
	// One that cannot be read is no sign-in, which making the key says.
	if err == nil && !takes(raw) {
		why := &claudesettings.Unusable{Reason: claudesettings.OtherCredentials, Setting: "GOOGLE_APPLICATION_CREDENTIALS"}
		found = &claudesettings.Cloud{Kind: found.Kind, Region: found.Region, Project: found.Project, Unusable: why}
	}
	return dir, found, nil
}

// toMake reports whether c's key is one this package makes.
func toMake(c *claudesettings.Cloud) bool { return c != nil && c.Unusable == nil && c.Key == "" }

// files is the state of the files c's key is made of, which another
// once the owner signs in as someone else.
func (k *Keys) files(home string, c claudesettings.Cloud) string {
	paths := []string{filepath.Join(home, ".aws", "config"), filepath.Join(home, ".aws", "credentials")}
	if c.Kind == claudesettings.Vertex {
		paths = []string{k.googleFile(home, c.Credentials)}
	}
	var state strings.Builder
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintf(&state, "%d:%d", info.ModTime().UnixNano(), info.Size())
		}
		state.WriteByte(';')
	}
	return state.String()
}

// Drop forgets the key made, and any being made now.
func (k *Keys) Drop() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.of, k.key, k.until, k.read = source{}, "", time.Time{}, ""
	k.dropped++
}

func (k *Keys) drops() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.dropped
}

// Renew makes a key of the cloud the settings switch on where they hold
// none and the one made last ends soon, or the files it was made of
// have changed.
func (k *Keys) Renew(ctx context.Context) error { return k.renew(ctx, false, k.drops()) }

// renew is Renew, which where anew says so makes a key whatever the one
// kept. It keeps none where a Drop came after the since drops.
func (k *Keys) renew(ctx context.Context, anew bool, since int) error {
	select {
	case k.making <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-k.making }()
	dir, found, err := k.look()
	if err != nil || !toMake(found) {
		return err
	}
	of, read := sourceOf(*found), k.files(dir, *found)
	k.mu.Lock()
	dropped := k.dropped != since
	good := !anew && k.of == of && k.read == read && k.now().Add(ahead).Before(k.until)
	k.mu.Unlock()
	if dropped || good {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, k.limit)
	defer cancel()
	now := k.now()
	key, until, err := k.mint(ctx, dir, *found, now)
	if err != nil {
		return err
	}
	// A monotonic clock stands still while the PC sleeps, and the key
	// ends by the wall's.
	until = until.Round(0)
	if !until.After(now) {
		return ErrSignIn
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.dropped == since {
		k.of, k.key, k.until, k.read = of, key, until, read
	}
	return nil
}

// SignIn runs the command the settings name now for a sign-in, as they
// have it and with the environment they give, outside any sandbox, and
// then makes a key anew. Only the owner's press calls it: nothing a bot
// sends reaches it, and it takes nothing.
func (k *Keys) SignIn(ctx context.Context) error {
	if !k.signing.TryLock() {
		return ErrSigningIn
	}
	defer k.signing.Unlock()
	since := k.drops()
	dir, found, err := k.look()
	if err != nil {
		return err
	}
	switch {
	case found == nil:
		return ErrNoRefresh
	case found.Unusable != nil:
		return errorx.Wrap(ErrUnusable, strings.TrimSpace(string(found.Unusable.Reason)+" "+found.Unusable.Setting))
	case found.Refresh == "":
		return ErrNoRefresh
	case k.system == "windows":
		return ErrByHand
	}
	given, err := claudesettings.Env(dir)
	if err != nil {
		return err
	}
	// The command signs in to the profile the key is made of.
	if found.Profile != "" {
		given = append(given, "AWS_PROFILE="+found.Profile)
	}
	env := append(os.Environ(), given...)
	env = append(env, "PATH="+toolPath(lookup(env, "PATH"), dir))
	limited, cancel := context.WithTimeout(ctx, signInLimit)
	defer cancel()
	command := shell(limited, k.system, found.Refresh)
	command.Dir, command.Env = dir, env
	// What it prints may hold a credential, so nobody reads it.
	if command.Run() != nil {
		return ErrSignIn
	}
	// Whoever signed in now may be another than the key is of.
	return k.renew(ctx, true, since)
}

// lookup is the last value env gives name.
func lookup(env []string, name string) string {
	for _, entry := range slices.Backward(env) {
		if value, is := strings.CutPrefix(entry, name+"="); is {
			return value
		}
	}
	return ""
}

// toolPath is path with the folders a cloud's tool is installed in
// after it: an app opened from a menu, on macOS above all, has none of
// them.
func toolPath(path, home string) string {
	return strings.Join([]string{path, "/opt/homebrew/bin", "/usr/local/bin",
		filepath.Join(home, ".local", "bin"), filepath.Join(home, "google-cloud-sdk", "bin")},
		string(os.PathListSeparator))
}
