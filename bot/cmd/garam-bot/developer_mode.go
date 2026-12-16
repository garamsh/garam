package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"strings"

	"github.com/spf13/cobra"
)

// developerModeFile is the file whose presence starts the packaged daemon in developer mode
// (ADR 0078). Only root writes it; the user unit names it to --developer-mode-file.
const developerModeFile = "/etc/garam-bot/developer-mode"

// daemonUnit is the packaged daemon's unit, a systemd --user unit (ADR 0100).
const daemonUnit = "garam-bot-daemon.service"

// newDeveloperModeCommand returns the "garam-bot developer-mode" subcommand, which sets or clears the
// file that starts the packaged daemon in developer mode and restarts the daemon. It takes no path:
// the polkit action in packaging/ runs it as root, bound to this program and its first argument.
func newDeveloperModeCommand() *cobra.Command {
	return &cobra.Command{
		Use:       "developer-mode on|off",
		Short:     "Start the packaged daemon in developer mode, or take that back, and restart it; run as root",
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"on", "off"},
		RunE: func(command *cobra.Command, args []string) error {
			return setDeveloperMode(command.Context(), args[0] == "on", developerModeFile, restartDaemon)
		},
	}
}

// setDeveloperMode writes or removes file, then has restart start the daemon again so that it reads
// it. A file that is already as asked is left as it is and the daemon is restarted all the same, so a
// run that failed at the restart can be repeated.
func setDeveloperMode(ctx context.Context, on bool, file string, restart func(context.Context) error) error {
	if on {
		if err := os.WriteFile(file, nil, 0o644); err != nil { //nolint:gosec // G306: a flag the daemon's account reads; its content is empty
			return fmt.Errorf("set developer mode: %w", err)
		}
	} else if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear developer mode: %w", err)
	}
	return restart(ctx)
}

// restartDaemon restarts the daemon's unit, which starts it where it is down. The daemon is the
// person's own systemd --user service (ADR 0100), so the command run as root restarts the unit of
// the person pkexec or sudo ran it for.
func restartDaemon(ctx context.Context) error {
	args, err := userUnitRestart(os.Getenv)
	if err != nil {
		return err
	}
	output, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput() //nolint:gosec // G204: the unit and an account name the system resolved
	if err != nil {
		return fmt.Errorf("restart %s: %w: %s", daemonUnit, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// userUnitRestart is systemctl's arguments that restart the daemon's user unit of the person whose
// uid pkexec names in PKEXEC_UID, or sudo in SUDO_UID, read through getenv.
func userUnitRestart(getenv func(string) string) ([]string, error) {
	uid := getenv("PKEXEC_UID")
	if uid == "" {
		uid = getenv("SUDO_UID")
	}
	if uid == "" {
		return nil, fmt.Errorf("restart %s: no PKEXEC_UID or SUDO_UID names whose daemon to restart; run `systemctl --user restart %s` as that person", daemonUnit, daemonUnit)
	}
	account, err := user.LookupId(uid)
	if err != nil {
		return nil, fmt.Errorf("restart %s: find the account of uid %s: %w", daemonUnit, uid, err)
	}
	return []string{"--user", "--machine=" + account.Username + "@", "restart", daemonUnit}, nil
}
