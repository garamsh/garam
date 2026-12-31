package guest

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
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
	if cfg.confined {
		if err := restarted(); err != nil {
			return fmt.Errorf("run: %w", err)
		}
	} else if cfg.landlock {
		return fmt.Errorf("run: %w", confineAndRestart(cfg, args))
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
		go (&helper{cfg: cfg}).forward(forward, "")
	}
	calls, err := callbacks(cfg)
	if err != nil {
		return err
	}
	defer calls.finish()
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

// drainCallbacks is how long the connections being joined may still take once the command has ended:
// what it answered with last is still on its way out.
const drainCallbacks = 5 * time.Second

// joined are the connections of the inherited listener being joined to the command's port.
type joined struct {
	mu     sync.Mutex
	ending bool
	active sync.WaitGroup
}

// callbacks joins each connection to the inherited listener to the command's loopback port, where the
// flags ask for it. The listener is a copy, so the command inherits none.
func callbacks(cfg serveConfig) (*joined, error) {
	j := &joined{}
	if cfg.callback == 0 {
		return j, nil
	}
	if cfg.inherit != 0 {
		return nil, errors.New("run: a callback port and inherited descriptors cannot both be asked for")
	}
	inherited := os.NewFile(ListenFD, "callback")
	listener, err := net.FileListener(inherited)
	if err := errors.Join(err, inherited.Close()); err != nil {
		return nil, fmt.Errorf("run: the inherited listener: %w", err)
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.callback))
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			j.mu.Lock()
			if j.ending {
				j.mu.Unlock()
				conn.Close()
				continue
			}
			j.active.Add(1)
			j.mu.Unlock()
			go func() {
				defer j.active.Done()
				to, err := net.Dial("tcp", address)
				if err != nil {
					conn.Close()
					return
				}
				join(to, conn, bufio.NewReader(conn))
			}()
		}
	}()

	return j, nil
}

// finish waits, for drainCallbacks at most, for the connections being joined.
func (j *joined) finish() {
	j.mu.Lock()
	j.ending = true
	j.mu.Unlock()
	done := make(chan struct{})
	go func() {
		j.active.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drainCallbacks):
	}
}
