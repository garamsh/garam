package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
)

// daemonUnit is the packaged daemon's unit, a systemd --user unit (ADR 0100).
const daemonUnit = "garam-bot-daemon.service"

// systemWants is where `systemctl enable` linked the system service of an earlier release, which
// the package that replaces it with the user unit no longer ships.
const systemWants = "/etc/systemd/system/multi-user.target.wants/" + daemonUnit

// newSystemStateCommand returns the "garam-bot system-state" subcommand, which moves what the system
// service of an earlier release kept to the person's own daemon, once, after the person agreed in
// the desktop app (ADR 0100 decision 4). The polkit action in packaging/ runs it as root, bound to
// this program and its first argument; the folder it copies to must already be the folder of the
// person pkexec names, so no other account's folder is written.
func newSystemStateCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "system-state",
		Short: "Move the system service's state to the person's own daemon; run as root, through pkexec",
	}
	command.AddCommand(&cobra.Command{
		Use:   "move DIR",
		Short: "Copy " + systemStateDir + " into DIR, the caller's own empty state folder, and turn the system service off, leaving the old state in place",
		Args:  cobra.ExactArgs(1),
		RunE: func(command *cobra.Command, args []string) error {
			owner, err := callerUID(os.Getenv)
			if err != nil {
				return err
			}
			return moveSystemState(command.Context(), systemStateDir, args[0], owner, turnOffSystemService)
		},
	})
	return command
}

// callerUID is the uid of the person pkexec ran the command for, PKEXEC_UID, or sudo, SUDO_UID.
func callerUID(getenv func(string) string) (int, error) {
	for _, key := range []string{"PKEXEC_UID", "SUDO_UID"} {
		if value := getenv(key); value != "" {
			uid, err := strconv.Atoi(value)
			if err != nil || uid < 0 {
				return -1, fmt.Errorf("%s=%q is not a uid", key, value)
			}
			return uid, nil
		}
	}
	return -1, errors.New("no PKEXEC_UID or SUDO_UID names whose daemon the state moves to; run it through pkexec")
}

// moveSystemState copies the system service's state at from into to, which must be an empty folder
// owned by owner, mode 0700, giving owner every copy, and then has turnOff turn the system service
// off. It copies folders, files and symbolic links, and leaves sockets and anything else a running
// service makes. The old state is left as it is, so that the person can go back (ADR 0100). Both
// folders are opened as roots, so that no link in either leads a write or a read outside them.
func moveSystemState(ctx context.Context, from, to string, owner int, turnOff func(context.Context) error) error {
	target, err := os.OpenRoot(to)
	if err != nil {
		return fmt.Errorf("open the state folder: %w", err)
	}
	defer func() { _ = target.Close() }()
	// The folder is checked once open, so that it cannot be swapped for another after the check.
	if err := checkStateTarget(target, to, owner); err != nil {
		return err
	}
	source, err := os.OpenRoot(from)
	if err != nil {
		return fmt.Errorf("open the system service's state: %w", err)
	}
	defer func() { _ = source.Close() }()
	if err := fs.WalkDir(source.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		return copyStateEntry(source, target, name, entry, owner)
	}); err != nil {
		return fmt.Errorf("copy the system service's state: %w", err)
	}
	return turnOff(ctx)
}

// checkStateTarget refuses a folder that is not owner's alone or that holds anything already: the
// move fills a new daemon's state and never mixes two.
func checkStateTarget(target *os.Root, dir string, owner int) error {
	info, err := target.Stat(".")
	if err != nil {
		return fmt.Errorf("the state folder: %w", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(stat.Uid) != owner || info.Mode().Perm() != 0o700 {
		return fmt.Errorf("the state folder %s must be a folder of uid %d with mode 0700", dir, owner)
	}
	entries, err := fs.ReadDir(target.FS(), ".")
	if err != nil {
		return fmt.Errorf("the state folder: %w", err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("the state folder %s holds files already; the system service's state is moved into an empty one alone", dir)
	}
	return nil
}

// copyStateEntry copies one entry of the old state into the new, owned by owner with its mode.
func copyStateEntry(source, target *os.Root, name string, entry fs.DirEntry, owner int) error {
	info, err := entry.Info()
	if err != nil {
		return err
	}
	switch {
	case entry.IsDir():
		if err := target.Mkdir(name, info.Mode().Perm()); err != nil {
			return err
		}
		if err := target.Chmod(name, info.Mode().Perm()); err != nil {
			return err
		}
	case info.Mode().Type() == fs.ModeSymlink:
		link, err := source.Readlink(name)
		if err != nil {
			return err
		}
		if err := target.Symlink(link, name); err != nil {
			return err
		}
	case info.Mode().IsRegular():
		if err := copyStateFile(source, target, name, info.Mode().Perm()); err != nil {
			return err
		}
	default:
		// A socket or a pipe belongs to the service that made it, which runs no more.
		return nil
	}
	return target.Lchown(name, owner, -1)
}

// copyStateFile copies one regular file, creating it new with mode.
func copyStateFile(source, target *os.Root, name string, mode fs.FileMode) error {
	in, err := source.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := target.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return target.Chmod(name, mode)
}

// turnOffSystemService stops the system service of an earlier release and takes away the link that
// started it at boot. Its unit file left with that release's package, so `systemctl disable` would
// not find it; a service that is not loaded is already stopped.
func turnOffSystemService(ctx context.Context) error {
	output, err := exec.CommandContext(ctx, "systemctl", "stop", daemonUnit).CombinedOutput()
	var exit *exec.ExitError
	// systemctl answers 5 for a unit that is not loaded.
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 5) {
		return fmt.Errorf("stop the system service: %w: %s", err, strings.TrimSpace(string(output)))
	}
	if info, err := os.Lstat(systemWants); err == nil && info.Mode().Type() == fs.ModeSymlink {
		if err := os.Remove(systemWants); err != nil {
			return fmt.Errorf("stop the system service starting at boot: %w", err)
		}
	}
	if output, err := exec.CommandContext(ctx, "systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("reload systemd: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
