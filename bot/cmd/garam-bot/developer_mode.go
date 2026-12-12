package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

// developerModeFile is the file whose presence starts the packaged daemon in developer mode
// (ADR 0078). Only root writes it; the start script reads it.
const developerModeFile = "/etc/garam-bot/developer-mode"

// daemonUnit is the packaged daemon's system unit.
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

// restartDaemon restarts the daemon's unit, which starts it where it is down.
func restartDaemon(ctx context.Context) error {
	output, err := exec.CommandContext(ctx, "systemctl", "restart", daemonUnit).CombinedOutput()
	if err != nil {
		return fmt.Errorf("restart %s: %w: %s", daemonUnit, err, strings.TrimSpace(string(output)))
	}
	return nil
}
