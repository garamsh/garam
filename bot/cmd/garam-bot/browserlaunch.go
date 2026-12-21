package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/garamsh/garam/bot/pkg/browserpin"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/screen"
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
	// A folder of the Bot's by a name that is the same for each of its starts, so its profile, and a
	// sign-in made in it, stay; the name is a digest, as a Bot's name is no path.
	sum := sha256.Sum256([]byte(bot))
	own := filepath.Join(l.cfg.browser.dir, "bots", hex.EncodeToString(sum[:])[:16])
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
