package guest

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

// run confines the helper with Landlock, joins the sandbox's proxy port to the egress proxy where
// one is named, and runs the command after the flags on the helper's own standard streams, ending
// with its exit code. It serves nothing: it is a Command's stage, one command run once
// (hostworkspace.Sandbox).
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
	if cfg.egress != "" {
		forward, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.proxyPort)))
		if err != nil {
			return fmt.Errorf("run: listen at the proxy port: %w", err)
		}
		g := &helper{cfg: cfg}
		go g.forward(forward)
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
