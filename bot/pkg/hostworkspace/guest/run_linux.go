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

// firstInherited is the first descriptor the run stage's command can inherit; 0 to 2 are the
// helper's own standard streams, which it passes on.
const firstInherited = 3

// run confines the helper with Landlock and runs the command after the flags on the helper's own
// standard streams, ending with its exit code. It serves nothing: it is the stage of the sandbox
// hostworkspace.Sandbox.Check builds, one command run once, and of the browser's, which also asks
// for the egress proxy to be reached at the proxy port (--egress), for a file-creation mask
// (--umask) and for the descriptors the caller passed in from 3 up (--inherit-fds).
func run(args []string) error {
	cfg, err := parseServe(args)
	if err != nil {
		return err
	}
	if len(cfg.entrypoint) == 0 {
		return errors.New("run: no command")
	}
	if err := checkNoLinks(cfg.noLinks); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	if cfg.landlock {
		if err := confine(cfg.writable, cfg.egress, cfg.socketDirs); err != nil {
			return fmt.Errorf("run: confine: %w", err)
		}
	}
	if cfg.umask != "" {
		mask, err := strconv.ParseUint(cfg.umask, 8, 16)
		if err != nil || mask > 0o777 {
			return fmt.Errorf("run: the file-creation mask %q is not an octal permission", cfg.umask)
		}
		syscall.Umask(int(mask))
	}
	if cfg.egress != "" {
		forward, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.proxyPort)))
		if err != nil {
			return fmt.Errorf("run: listen at the proxy port: %w", err)
		}
		go (&helper{cfg: cfg}).forward(forward)
	}
	cmd := exec.Command(cfg.entrypoint[0], cfg.entrypoint[1:]...) //nolint:gosec // the sandbox's caller names the command
	cmd.Dir = cfg.workdir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	for fd := firstInherited; fd < firstInherited+cfg.inherit; fd++ {
		cmd.ExtraFiles = append(cmd.ExtraFiles, os.NewFile(uintptr(fd), "inherited"))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("run: start the command: %w", err)
	}

	return entrypointEnded(cmd.Wait())
}
