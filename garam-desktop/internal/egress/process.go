package egress

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/garamsh/garam/bot/api/egresssocket"
)

// Binary is the name of the gateway's program, which ships beside the
// app's from the sluice release whose egressapi and sealed modules the
// app links: the control API holds within one release (bot ADR 0096
// decision 5).
const Binary = "sluice"

// startTimeout bounds how long Run waits for a gateway it started to
// answer on its control socket.
const startTimeout = 10 * time.Second

// FindBinary answers the gateway's program: the one beside the app's
// own executable, or else the one on PATH.
func FindBinary() (string, error) {
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), Binary)
		if info, err := os.Stat(beside); err == nil && !info.IsDir() {
			return beside, nil
		}
	}
	return exec.LookPath(Binary)
}

// Process runs the gateway's program as the owner's process.
type Process struct {
	binary string
	dir    string
	log    *slog.Logger
}

// NewProcess returns the Process that runs binary with its folders in
// dir, logging what the gateway writes to log.
func NewProcess(binary, dir string, log *slog.Logger) *Process {
	return &Process{binary: binary, dir: dir, log: log}
}

// Run makes the gateway's folders, each the owner's and mode 0700,
// starts the gateway, which makes its key there the first time, and
// answers once the gateway answers on its control socket, or fails.
// The gateway runs until ctx ends; done closes once it has exited.
func (p *Process) Run(ctx context.Context) (done <-chan struct{}, err error) {
	keys := filepath.Join(p.dir, "keys")
	for _, d := range []string{p.dir, keys, egresssocket.Sockets(p.dir)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, errorOf("make the gateway's folder", err)
		}
		// A folder made before with a wider mode is narrowed: the mode is
		// what keeps another of the owner's processes off the sockets.
		if err := os.Chmod(d, 0o700); err != nil {
			return nil, errorOf("narrow the gateway's folder", err)
		}
	}
	control := egresssocket.Control(p.dir)
	cmd := exec.CommandContext(ctx, p.binary, //nolint:gosec // the app names the program and every argument
		"--control", control, "--state", p.dir, "--keys", keys, "--create-key")
	cmd.Stdout = logWriter{log: p.log, stream: "stdout"}
	cmd.Stderr = logWriter{log: p.log, stream: "stderr"}
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		return nil, errorOf("start the egress gateway", err)
	}
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		if ctx.Err() == nil {
			p.log.Error("the egress gateway exited", "error", waitErr)
		}
		close(exited)
	}()
	gateway := New(p.dir)
	wait, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		if ready, _ := gateway.Ready(wait); ready {
			return exited, nil
		}
		select {
		case <-exited:
			return nil, errorOf("start the egress gateway", errors.Join(ErrNotRunning, waitErr))
		case <-wait.Done():
			return exited, errorOf("start the egress gateway", fmt.Errorf("%w: no answer on %s in %s", ErrNotRunning, control, startTimeout))
		case <-tick.C:
		}
	}
}

// logWriter writes each line the gateway writes to log: its log lines
// hold no value, sealed value, header value, path or query.
type logWriter struct {
	log    *slog.Logger
	stream string
}

func (w logWriter) Write(b []byte) (int, error) {
	w.log.Info(string(trimNewline(b)), "stream", w.stream)
	return len(b), nil
}

func trimNewline(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
