package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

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
}

func newBrowserLauncher(cfg daemonConfig) *browserLauncher { return &browserLauncher{cfg: cfg} }

// Launch starts the browser for bot, which reaches hosts and no others.
func (l *browserLauncher) Launch(ctx context.Context, bot string, hosts []string) (screen.Target, error) {
	pin := l.pin.Load()
	if pin == nil {
		return nil, errors.New("the browser target has no browser: no pin is read on this PC")
	}
	build, _, err := pin.Browser()
	if err != nil {
		return nil, fmt.Errorf("the browser target has no browser: %w", err)
	}
	sandbox, err := hostworkspace.NewSandbox(hostworkspace.SandboxConfig{Bwrap: l.cfg.sandbox.bwrap, HelperArgs: []string{guestCommand}})
	if err != nil {
		return nil, err
	}
	own := l.own(bot)
	spec := hostworkspace.BrowserSpec{Executable: build, Profile: filepath.Join(own, "profile"), Downloads: filepath.Join(own, "downloads"), Hosts: hosts}
	for _, d := range []string{spec.Profile, spec.Downloads} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(l.cfg.sandbox.runtimeDir, 0o700); err != nil {
		return nil, err
	}
	spec.RuntimeDir = l.cfg.sandbox.runtimeDir
	browser, err := sandbox.StartBrowser(spec)
	if err != nil {
		return nil, err
	}
	target, err := screen.NewBrowser(ctx, browser, hosts)
	if err != nil {
		return nil, errors.Join(err, browser.Close())
	}

	return target, nil
}

// own is the folder of the Bot's by a name that is the same for each of its starts, so its profile, and a
// sign-in made in it, stay; the name is a digest, as a Bot's name is no path.
func (l *browserLauncher) own(bot string) string {
	sum := sha256.Sum256([]byte(bot))
	return filepath.Join(l.cfg.browser.dir, "bots", hex.EncodeToString(sum[:])[:16])
}

// Clear empties the Bot's profile: its cookies, its sign-ins and what its pages stored (SCREEN-7). Its
// downloads stay, as they are files the Bot was given and not what a page remembers. The browser is
// closed before, which the screen manager does.
func (l *browserLauncher) Clear(_ context.Context, bot string) error {
	profile := filepath.Join(l.own(bot), "profile")
	if err := os.RemoveAll(profile); err != nil {
		return fmt.Errorf("empty the Bot's browser profile: %w", err)
	}

	return os.MkdirAll(profile, 0o700)
}

// Removable reports, as trash.ErrUnavailable, that what the Bot's browser saved cannot go to the trash.
func (l *browserLauncher) Removable(bot string) error {
	if l.cfg.browser.dir == "" {
		return nil
	}
	saved, err := os.ReadDir(filepath.Join(l.own(bot), "downloads"))
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(saved) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return trash.Available(filepath.Join(l.own(bot), "downloads"))
}

// Remove removes the Bot's browser folder, so that a Bot given its name finds none of its sign-ins.
// What the browser saved goes to the trash unless permanent.
func (l *browserLauncher) Remove(bot string, permanent bool) error {
	if l.cfg.browser.dir == "" {
		return nil
	}
	own := l.own(bot)
	if err := os.RemoveAll(filepath.Join(own, "profile")); err != nil {
		return fmt.Errorf("remove the Bot's browser profile: %w", err)
	}
	downloads := filepath.Join(own, "downloads")
	// The name says in the trash whose the files were.
	named := filepath.Join(own, "bot-"+bot+"-downloads")
	if !permanent {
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
