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

// Binary is the name of the gateway's program, which the app's packages
// ship, built from the sluice release whose egressapi and sealed
// modules the app links: the control API holds within one release (bot
// ADR 0096 decision 5). garam-desktop's go.mod names it as a tool.
const Binary = "sluice"

// LibDir is the folder, beside the app's own executable's, that the
// garam-desktop package and the AppImage install the gateway's program
// in: /usr/lib/garam for /usr/bin/garam-desktop. It is not on PATH, so a
// sluice another package installs is not the app's. A version of the
// garam package's holds the program and the app in one folder
// (ADR-0395).
const LibDir = "../lib/garam"

// startTimeout bounds how long Run waits for a gateway it started to
// answer on its control socket.
const startTimeout = 10 * time.Second

// restartAfter is how long Keep waits before it starts a gateway that
// exited again, doubled for each start in a row that did not last
// stableAfter, up to restartMax.
var (
	restartAfter = time.Second
	restartMax   = time.Minute
	stableAfter  = time.Minute
)

// FindBinary answers the gateway's program: the one the app's package
// installed, or the one beside the app's own executable, or else the
// one on PATH.
func FindBinary() (string, error) {
	if self, err := os.Executable(); err == nil {
		if found, ok := findBeside(self); ok {
			return found, nil
		}
	}
	return exec.LookPath(Binary)
}

// findBeside answers the gateway's program of the app whose executable
// is self: in LibDir, or else in the executable's own folder.
func findBeside(self string) (string, bool) {
	dir := filepath.Dir(self)
	for _, path := range []string{filepath.Join(dir, LibDir, Binary), filepath.Join(dir, Binary)} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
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

// TokenBroker is the socket the gateway asks the desktop's token broker
// on, in the gateway's folder (ADR-0346).
func (p *Process) TokenBroker() string { return egresssocket.TokenBroker(p.dir) }

// Run makes the gateway's folders, each the owner's and mode 0700,
// starts the gateway, which makes its key there the first time and asks
// the desktop's token broker on TokenBroker for an app connection's
// token, and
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
		"--control", control, "--state", p.dir, "--keys", keys, "--create-key", "--token-broker", "unix://"+p.TokenBroker())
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

// Keep runs the gateway until ctx ends, and starts it again when it
// exits or fails to start, so a gateway that died does not leave the
// bots' secrets and model keys out of reach until the app is started
// again. The table a gateway holds is in its memory, so up is called
// each time the gateway answers, with again set after the first, for
// the caller to put the table in. Keep answers once ctx has ended and
// the gateway with it.
func (p *Process) Keep(ctx context.Context, up func(ctx context.Context, again bool)) {
	wait := restartAfter
	started := false
	for ctx.Err() == nil {
		began := time.Now()
		done, err := p.Run(ctx)
		if err != nil {
			p.log.Error("start the egress gateway", "error", err)
		}
		if done != nil {
			if err == nil {
				up(ctx, started)
				started = true
			}
			<-done
		}
		if time.Since(began) >= stableAfter {
			wait = restartAfter
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, restartMax)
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
