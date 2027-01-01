package egress

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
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
// garam package installs the gateway's program in: /usr/lib/garam for
// /usr/bin/garam-desktop. It is not on PATH, so a sluice another package
// installs is not the app's. A version of the package's holds the program
// and the app in one folder (ADR-0395).
const LibDir = "../lib/garam"

// fakeIPs is the range a VPN or a proxy on a PC may answer names from
// instead of their addresses. The gateway takes one for a name that its
// table has.
const fakeIPs = "198.18.0.0/15"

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
	// home holds the gateway's keys and the certificate authorities it
	// makes, which every generation uses, and dir its sockets.
	home, dir string
	log       *slog.Logger
}

// NewProcess returns the Process that runs binary with its keys in home
// and its sockets in dir, logging what the gateway writes to log.
func NewProcess(binary, home, dir string, log *slog.Logger) *Process {
	return &Process{binary: binary, home: home, dir: dir, log: log}
}

// Run makes the gateway's folders and starts the gateway, which makes
// its key there the first time and asks the socket
// egresssocket.TokenBroker for an app connection's token (ADR-0346). It
// answers once the gateway answers on its control socket, or fails.
// The gateway runs until ctx ends; done closes once it has exited.
func (p *Process) Run(ctx context.Context) (done <-chan struct{}, err error) {
	if err := makeFolders(p.home, p.dir); err != nil {
		return nil, err
	}
	control := egresssocket.Control(p.dir)
	// One that an app which was killed left behind may listen there still,
	// of another release perhaps. It would answer until the new one listens,
	// and be given the table.
	if err := removeSocket(control); err != nil {
		return nil, errorOf("remove an old socket of the gateway's", err)
	}
	cmd := exec.CommandContext(ctx, p.binary, //nolint:gosec // the app names the program and every argument
		arguments(control, p.home, filepath.Join(p.home, "keys"), egresssocket.TokenBroker(p.dir))...)
	cmd.Args[0] = Binary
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
	// It is asked whether it answers, and is given no table.
	gateway := New(p.dir, func(context.Context, string) ([]netip.Addr, error) { return nil, nil })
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

// arguments are the gateway's, as the unit of garam's Linux gives them
// too: its control socket, the folders of what it keeps, and the socket it
// asks for an app connection's token.
func arguments(control, state, keys, broker string) []string {
	return []string{"--control", control, "--state", state, "--keys", keys, "--create-key",
		"--token-broker", "unix://" + broker, "--fake-ip-range", fakeIPs}
}

// removeSocket removes the socket at path, and nothing that is none.
func removeSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode().Type() != fs.ModeSocket {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Remove(path)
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
