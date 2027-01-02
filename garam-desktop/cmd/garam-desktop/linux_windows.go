package main

import (
	"context"
	"os"
	"runtime"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/thispc"
	"github.com/garamsh/garam/garam-desktop/internal/wsl"
)

// thisMac is what this Windows PC gives the app of garam's Linux, or why it
// holds none. What WSL lets it do is asked at a set-up.
func thisMac(ctx context.Context) (mac, app.NoBots, string, error) {
	memory, err := thispc.Memory(ctx)
	if err != nil {
		return mac{}, "", "", err
	}
	if why := whyNoWindows(runtime.GOARCH, memory.Total, linuxsetup.HasHolder()); why != "" {
		return mac{}, why, "", nil
	}
	at, err := folders.GaramsLinux(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return mac{}, "", "", err
	}
	item, err := linuxsetup.LoginItem()
	if err != nil {
		return mac{}, "", "", err
	}
	exe, err := wsl.System()
	if err != nil {
		return mac{}, "", "", err
	}
	return mac{
		at:   at,
		item: item,
		open: linuxsetup.OpenHolder,
		is:   linuxsetup.IsHolder,
		free: func() (int64, error) { return linuxsetup.FreeAt(at.Disks) },
		old:  func() bool { return false },
		check: func(ctx context.Context) error {
			pc, err := wsl.ThisPC(at.Disks)
			if err != nil {
				return err
			}
			return linuxsetup.Checked(pc.Check(ctx))
		},
		distributions: wsl.Distributions{WSL: exe, Folder: at.Disks, Development: app.Version == "", Locations: wsl.Locations},
		settings:      linuxsetup.OpenLoginSettings,
	}, "", "", nil
}
