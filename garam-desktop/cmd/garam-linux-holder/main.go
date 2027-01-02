//go:build darwin && cgo

// Command garam-linux-holder holds garam's Linux on a Mac (ADR-0477):
// it starts the machine from the system that was brought and checked,
// gives it the key of the logins, joins the app to it, and ends it in
// order when it is told to end or the person removed the app.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/thispc"
	"github.com/garamsh/garam/garam-desktop/internal/update"
)

// version is the app's, which the build stamps.
var version = ""

func main() {
	told, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "garam-linux-holder:", err)
		if !told {
			os.Exit(1)
		}
	}
}

// run holds the Linux. told says that the app learns of err from elsewhere
// than the exit, which then says that nothing is to start this again.
func run() (told bool, err error) {
	at, err := folders.GaramsLinux(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return false, err
	}
	if !holder.Stays(os.Args[1:], at.Removing(), at.LoginOff()) {
		return false, nil
	}
	for _, dir := range []string{at.Disks, at.Systems, at.Programs, at.Bridge, filepath.Dir(at.Log)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return false, err
		}
	}
	file, err := holder.OpenLog(at.Log)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	log := slog.New(slog.NewTextHandler(file, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ctx, removed := context.WithCancel(ctx)
	defer removed()
	app, err := holder.ThisApp()
	if err != nil {
		return false, err
	}
	go func() {
		if app.WaitRemoved(ctx) == nil {
			log.Info("the app was removed, and garam's Linux ends")
			removed()
		}
	}()
	console, err := holder.NewConsole()
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, console.Close()) }()
	memory, err := thispc.Memory(ctx)
	if err != nil {
		return false, err
	}
	free := func() (int64, error) { return linuxsetup.FreeAt(at.Disks) }
	program := &holder.Program{
		Holder: &holder.Holder{
			Folder: bridge.Folder(at.Bridge),
			Work:   filepath.Join(at.Disks, "work.img"),
			Told: bridge.Told{Addresses: thispc.Addresses, Memory: thispc.Memory, Disk: func(context.Context) (bridge.Disk, error) {
				n, err := free()
				full := holder.StoppedAt(at.Full()) != holder.StoppedNone
				return bridge.Disk{Free: uint64(max(n, 0)), Full: full}, err //nolint:gosec // not negative
			}},
			Sleeps: holder.Sleeps,
			Log:    log,
		},
		Logins:    filepath.Join(at.Disks, "logins.img"),
		Keys:      holder.Keychain{},
		Systems:   update.NewLinuxSystems("", update.PackagesKey(), at.Systems, version),
		Programs:  update.NewLinuxPrograms("", update.PackagesKey(), at.Programs, version),
		OlderMark: at.Older(),
		Machine: func(s holder.Spec) (holder.Machine, error) {
			m, err := holder.NewVM(s)
			if err != nil {
				return nil, err
			}
			return m, nil
		},
		Spec:     holder.Spec{Memory: holder.MemoryOf(memory.Total), CPUs: runtime.NumCPU(), Console: console},
		Said:     console.Last,
		Began:    func() error { return holder.Unsay(at.Why()) },
		Room:     free,
		FullMark: at.Full(),
	}
	err = program.Run(ctx)
	if err != nil {
		log.Error("garam's Linux is not held", "error", err, "console", console.Last())
	}
	said := holder.Say(at.Why(), err)
	return said == nil && holder.Told(err), errors.Join(err, said)
}
