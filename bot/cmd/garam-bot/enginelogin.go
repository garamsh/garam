package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// newEngineLoginCommand is `garam-bot engine-login import HARNESS`: it copies the login the owner
// made with the engine's own command (`codex login`, `opencode auth login`) into the folder
// the daemon's --engine-login-dir names (ADR 0064). The copy holds no link and has private modes,
// and nothing of it is printed.
func newEngineLoginCommand() *cobra.Command {
	root := &cobra.Command{Use: "engine-login", Short: "Give the daemon the owner's own login for an engine"}
	var dir, from string
	imp := &cobra.Command{
		Use:   "import HARNESS",
		Short: "Copy the engine's login folder into the daemon's engine login folder",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			harness := args[0]
			where, ok := hostworkspace.EnginePath[harness]
			if !ok {
				return fmt.Errorf("%q has no known engine login: codex or opencode", harness)
			}
			if from == "" && harness == "opencode" {
				// opencode keeps its login in a database of its own: its export command is the one
				// way out of it (ADR 0068).
				exported, cleanup, err := exportOpencode(cmd.Context())
				if err != nil {
					return err
				}
				defer cleanup()
				from = exported
			}
			if from == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				from = filepath.Join(home, where.Path)
			}
			if err := hostworkspace.ImportLogin(harness, from, dir); err != nil {
				return err
			}
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "the %s login was copied to %s\n", harness, filepath.Join(dir, harness))
			return err
		},
	}
	imp.Flags().StringVar(&dir, "dir", "", "the daemon's --engine-login-dir")
	imp.Flags().StringVar(&from, "from", "", "the engine's login folder, in the owner's home where the engine keeps it by default; for opencode a folder holding the auth.json that `opencode auth export` printed, made by this command where it is not given")
	_ = imp.MarkFlagRequired("dir")
	root.AddCommand(imp)

	return root
}

// exportOpencode runs the owner's `opencode auth export` and writes what it prints as auth.json in a
// folder of its own, which the caller removes with cleanup. Nothing it prints is shown.
func exportOpencode(ctx context.Context) (dir string, cleanup func(), err error) {
	out, err := exec.CommandContext(ctx, "opencode", "auth", "export").Output()
	if err != nil {
		return "", nil, fmt.Errorf("opencode auth export: %w", err)
	}
	dir, err = os.MkdirTemp("", "garam-opencode-export-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(dir) }
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), out, 0o600); err != nil {
		cleanup()
		return "", nil, err
	}

	return dir, cleanup, nil
}
