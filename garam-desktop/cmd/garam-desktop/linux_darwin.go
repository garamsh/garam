//go:build darwin && cgo

package main

import (
	"context"
	"os"
	"runtime"
	"syscall"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/thispc"
)

// thisMac is what this Mac gives the app of garam's Linux, or why it
// holds none, and its macOS.
func thisMac(ctx context.Context) (mac, app.NoBots, string, error) {
	memory, err := thispc.Memory(ctx)
	if err != nil {
		return mac{}, "", "", err
	}
	// One that cannot be read is empty, which holds nothing back.
	version, _ := syscall.Sysctl("kern.osproductversion")
	if why := whyNoLinux(runtime.GOARCH, memory.Total, version); why != "" {
		return mac{}, why, version, nil
	}
	at, err := folders.GaramsLinux(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return mac{}, "", version, err
	}
	return mac{
		at:       at,
		item:     linuxsetup.LoginItem(linuxsetup.HolderID),
		open:     linuxsetup.OpenHolder,
		is:       linuxsetup.IsHolder,
		key:      holder.Keychain{},
		free:     func() (int64, error) { return linuxsetup.FreeAt(at.Disks) },
		old:      func() bool { return olderMac(version) },
		settings: linuxsetup.OpenLoginSettings,
	}, "", version, nil
}
