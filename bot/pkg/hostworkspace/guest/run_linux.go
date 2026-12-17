package guest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// run confines the helper with Landlock and runs the command after the flags on the helper's own
// standard streams, ending with its exit code. It serves nothing and sends nothing out: it is the
// stage of the sandbox hostworkspace.Sandbox.Check builds, one command run once.
func run(args []string) error {
	cfg, err := parseServe(args)
	if err != nil {
		return err
	}
	if len(cfg.entrypoint) == 0 {
		return errors.New("run: no command")
	}
	if cfg.landlock {
		if err := confine(cfg.writable, cfg.egress, cfg.socketDirs); err != nil {
			return fmt.Errorf("run: confine: %w", err)
		}
	}
	cmd := exec.Command(cfg.entrypoint[0], cfg.entrypoint[1:]...) //nolint:gosec // the sandbox's caller names the command
	cmd.Dir = cfg.workdir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("run: start the command: %w", err)
	}

	return entrypointEnded(cmd.Wait())
}
