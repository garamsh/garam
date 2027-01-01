//go:build darwin && cgo

package main

import (
	"context"
	"os"
	"runtime"
	"syscall"

	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/thispc"
)

// thisMac is what this Mac gives the app of garam's Linux, and false
// where it holds none.
func thisMac(ctx context.Context) (mac, bool, error) {
	memory, err := thispc.Memory(ctx)
	if err != nil || !holdsLinux(runtime.GOARCH, memory.Total) {
		return mac{}, false, err
	}
	at, err := folders.GaramsLinux(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return mac{}, false, err
	}
	return mac{
		at:   at,
		item: linuxsetup.LoginItem(linuxsetup.HolderID),
		open: linuxsetup.OpenHolder,
		is:   linuxsetup.IsHolder,
		key:  holder.Keychain{},
		free: func() (int64, error) { return linuxsetup.FreeAt(at.Disks) },
		old: func() bool {
			version, err := syscall.Sysctl("kern.osproductversion")
			return err == nil && olderMac(version)
		},
	}, true, nil
}
