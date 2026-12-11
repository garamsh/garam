package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// newEngineLoginCommand is `garam-bot engine-login import HARNESS`: it copies the login the owner
// made with the engine's own command (`codex login`, `opencode auth login`, `agy`) into the folder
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
				return fmt.Errorf("%q is not an engine: codex, opencode or antigravity", harness)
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
	imp.Flags().StringVar(&from, "from", "", "the engine's login folder, in the owner's home where the engine keeps it by default")
	_ = imp.MarkFlagRequired("dir")
	root.AddCommand(imp)

	return root
}
