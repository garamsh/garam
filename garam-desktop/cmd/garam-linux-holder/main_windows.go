// Command garam-linux-holder holds garam's Linux on a Windows PC
// (ADR-0477): a distribution of garam's own, which it makes from the system
// that was brought and checked, joins the app to, and ends in order when it
// is told to end.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/garamsh/garam/garam-desktop/internal/bridge"
	"github.com/garamsh/garam/garam-desktop/internal/folders"
	"github.com/garamsh/garam/garam-desktop/internal/holder"
	"github.com/garamsh/garam/garam-desktop/internal/linuxsetup"
	"github.com/garamsh/garam/garam-desktop/internal/thispc"
	"github.com/garamsh/garam/garam-desktop/internal/update"
	"github.com/garamsh/garam/garam-desktop/internal/wsl"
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
// than the exit.
func run() (told bool, err error) {
	if err := holder.TakesItsRunsWithIt(); err != nil {
		return false, err
	}
	at, err := folders.GaramsLinux(folders.Env{Getenv: os.Getenv, Home: os.UserHomeDir})
	if err != nil {
		return false, err
	}
	if !holder.Stays(os.Args[1:], at.Removing(), at.LoginOff()) {
		return false, nil
	}
	// What fails before the log is open is read by nobody but the app.
	logging := false
	defer func() {
		if err != nil && !logging {
			err = errors.Join(err, holder.Say(at.Why(), err))
		}
	}()
	for _, dir := range []string{at.Disks, at.Systems, at.Programs, at.Bridge, filepath.Dir(at.Log)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return false, err
		}
		// Whatever the folder above allows, which the app's package may
		// add to (ADR-0477 decision 42).
		if err := wsl.Private(dir); err != nil {
			return false, err
		}
	}
	file, err := holder.OpenLog(at.Log)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	log := slog.New(slog.NewTextHandler(file, nil))
	logging = true
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ctx, end := context.WithCancel(ctx)
	defer end()
	asked, err := holder.ToldToEnd(ctx, at.Bridge, os.Getpid())
	if err != nil {
		return false, err
	}
	go func() {
		<-asked
		end()
	}()
	// A sign-out and a shutdown leave the Linux seconds to end in, and
	// Windows waits until this one returns (ADR-0477 decision 29).
	ran := make(chan struct{})
	unfollow, err := holder.SessionEnds(func() {
		log.Info("the session ends, and garam's Linux with it")
		end()
		<-ran
	})
	if err != nil {
		return false, err
	}
	defer unfollow()
	// Run before unfollow, which waits for the window to answer.
	defer close(ran)
	exe, err := wsl.System()
	if err != nil {
		return false, err
	}
	exe.Said = file
	distributions := wsl.Distributions{WSL: exe, Folder: at.Disks, Development: version == "", Locations: wsl.Locations}
	systems := update.NewLinuxSystems("", update.PackagesKey(), at.Systems, version)
	free := func() (int64, error) { return linuxsetup.FreeAt(at.Disks) }
	linux := &holder.Holder{
		Folder: bridge.Folder(at.Bridge),
		Work:   filepath.Join(at.Disks, holder.HeldName),
		Told: bridge.Told{Addresses: thispc.Addresses, Memory: thispc.Memory, Disk: func(context.Context) (bridge.Disk, error) {
			n, err := free()
			full := holder.StoppedAt(at.Full()) != holder.StoppedNone
			return bridge.Disk{Free: uint64(max(n, 0)), Full: full}, err //nolint:gosec // not negative
		}},
		Sleeps: holder.Sleeps,
		Log:    log,
	}
	linux.WithoutLoginsDisk()
	program := &holder.Distributed{
		Holder:        linux,
		Distributions: distributions,
		Rootfs: func() (string, io.ReadCloser, error) {
			got, err := systems.Rootfs()
			if err != nil {
				return "", nil, err
			}
			return got.Snapshot, got, nil
		},
		Programs:  update.NewLinuxPrograms("", update.PackagesKey(), at.Programs, version),
		OlderMark: at.Older(),
		Machine: func(name string, image, before update.LinuxImage) holder.Machine {
			m := wsl.NewMachine(distributions, exe, name, image.Sum)
			m.Image = func() (io.ReadCloser, error) { return os.Open(image.Path) }
			if before.Sum != "" {
				m.Keep = []string{before.Sum}
			}
			return m
		},
		Began:    func() error { return holder.Unsay(at.Why()) },
		Room:     free,
		FullMark: at.Full(),
	}
	err = program.Run(ctx)
	if err != nil {
		log.Error("garam's Linux is not held", "error", err)
	}
	said := holder.Say(at.Why(), err)
	return said == nil && holder.Told(err), errors.Join(err, said)
}
