package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declared "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/pkg/browserpin"
)

// The defaults of the browser pin's flags: where garam publishes browser-pin.json, and where the
// desktop package puts the garam packages public key.
const (
	defaultBrowserPinURL  = "https://dl.garam.sh/garam/browser/browser-pin.json"
	defaultBrowserPinKeys = "/usr/share/garam/packages-key.asc"
)

// browserConfig is what the browser target's pin is read with (bot ADR 0106 decision 4). With no pin
// address the daemon reads none and serves no browser.
type browserConfig struct {
	// pinURL is where browser-pin.json is; its signature is at the same address plus ".sig".
	pinURL string
	// keysFile holds the armored public keys a pin's signature must be one of, the garam packages key.
	keysFile string
	// dir is the folder the browser is unpacked under and the pin last read is kept in.
	dir string
}

// objectLister is the part of the place's service the pin's reading asks.
type objectLister interface {
	Objects(kind string) ([]v1alpha1.Entry, error)
}

// startBrowserPin starts the daily reading of the pin, which runs while some Bot declares an enabled
// browser target, until ctx ends. It starts nothing where no pin address is set or the keys file is
// missing, and refuses a keys file that is there and unreadable or holds no key. The manager that
// holds the build is given to launcher, which starts browsers from it and keeps a running browser's
// build from being pruned.
func startBrowserPin(ctx context.Context, launcher *browserLauncher, svc objectLister) error {
	cfg, logger := launcher.cfg.browser, launcher.cfg.options.Logger
	if cfg.pinURL == "" {
		return nil
	}
	armored, err := os.ReadFile(cfg.keysFile)
	if errors.Is(err, fs.ErrNotExist) {
		// The key ships in the desktop package; a daemon on a PC without it has no way to trust a pin,
		// so it reads none and a browser target has no browser. It is not a reason to stop the daemon.
		if logger != nil {
			logger.Warn("no browser pin is read: the trusted keys file is missing", "file", cfg.keysFile)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the pin's trusted keys: %w", err)
	}
	keys, err := browserpin.Keys(armored)
	if err != nil {
		return err
	}
	manager := browserpin.New(browserpin.Options{PinURL: cfg.pinURL, Dir: cfg.dir, Keys: keys, InUse: launcher.InUse, Logger: logger})
	launcher.pin.Store(manager)
	go manager.Run(ctx, func() bool {
		entries, err := svc.Objects(v1alpha1.KindBot)
		return err == nil && wantsBrowser(entries)
	})
	return nil
}

// wantsBrowser is whether any of the Bots declares an enabled browser target.
func wantsBrowser(entries []v1alpha1.Entry) bool {
	for _, entry := range entries {
		var bot declared.Bot
		if json.Unmarshal(entry.Object, &bot) != nil {
			continue
		}
		for _, target := range bot.Spec.ScreenTargets {
			if target.Kind == declared.ScreenBrowser && target.Enabled {
				return true
			}
		}
	}
	return false
}
