package hostworkspace

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// supported reports whether the host can run the sandbox: Linux can.
func supported() error { return nil }

// launch starts one run of the workspace's sandbox: its scratch folders made anew, the helper's
// socket, the egress proxy where the workspace sends out, and the sandbox's process, which dies with
// the provider's.
func (p *Provider) launch(name v1alpha1.Name, spec v1alpha1.Spec) (*process, error) {
	l := p.layout(name, p.sendsOut(spec))
	dir := p.cfg.dir(name)
	if err := os.RemoveAll(filepath.Join(dir, "scratch")); err != nil {
		return nil, err
	}
	for _, d := range []string{l.data, l.tmp, filepath.Join(l.run, filepath.Base(agentRunDir))} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	var seeded string
	if e := p.engine(spec); e != nil && e.Login != nil {
		p.loginMu.Lock()
		var err error
		seeded, err = seedLogin(e.Login, l.data, filepath.Join(".home", e.Login.Path))
		p.loginMu.Unlock()
		if err != nil {
			return nil, err
		}
	}
	log, err := openLog(filepath.Join(dir, "log"))
	if err != nil {
		return nil, err
	}
	defer log.Close()

	if err := os.Remove(l.control); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: l.control, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("the helper's socket: %w", err)
	}
	listener.SetUnlinkOnClose(false)
	listenerFile, err := listener.File()
	_ = listener.Close()
	if err != nil {
		return nil, fmt.Errorf("the helper's socket: %w", err)
	}
	defer listenerFile.Close()

	var egress *egressProxy
	cleanup := func() {
		if egress != nil {
			egress.close()
		}
		_ = os.Remove(l.control)
		if l.egress != "" {
			_ = os.RemoveAll(l.egress)
		}
	}
	if l.egress != "" {
		if err := os.RemoveAll(l.egress); err != nil {
			cleanup()
			return nil, err
		}
		if err := os.MkdirAll(l.egress, 0o700); err != nil {
			cleanup()
			return nil, err
		}
		rules := newEgressRules(spec.Egress, p.cfg.PublicNetwork)
		rules.any = p.cfg.Unsandboxed
		if egress, err = startEgress(filepath.Join(l.egress, egressSocketName), rules, p.log.With("workspace", name)); err != nil {
			cleanup()
			return nil, fmt.Errorf("the egress proxy: %w", err)
		}
	}

	argv := p.bubblewrap.args(p.sandbox(name, spec, l))
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the provider builds every argument
	cmd.Env = []string{"PATH=" + workspacePath}
	cmd.ExtraFiles = []*os.File{listenerFile}
	cmd.Stdout, cmd.Stderr = log, log
	// The sandbox dies with the thread that started it, which waits for it, so with the provider.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}

	proc := &process{done: make(chan struct{}), guest: newGuestClient(l.control)}
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the sandbox
		if err := cmd.Start(); err != nil {
			started <- err
			return
		}
		proc.pid = cmd.Process.Pid
		started <- nil
		proc.err = cmd.Wait()
		cleanup()
		p.saveLogin(name, spec, l.data, seeded)
		close(proc.done)
	}()
	if err := <-started; err != nil {
		cleanup()
		return nil, fmt.Errorf("start the sandbox: %w", err)
	}
	go p.awaitReady(name, proc)

	return proc, nil
}

// awaitReady marks the run ready once its helper answers, until the run ends.
func (p *Provider) awaitReady(name v1alpha1.Name, proc *process) {
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := proc.guest.ready(ctx)
		cancel()
		if err == nil {
			proc.ready.Store(true)
			p.log.Debug("the workspace is ready", "workspace", name)
			return
		}
		select {
		case <-proc.done:
			return
		case <-tick.C:
		}
	}
}

// openLog opens a workspace's log to append to, begun anew past maxLog.
func openLog(path string) (*os.File, error) {
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > maxLog {
		flags |= os.O_TRUNC
	}

	return os.OpenFile(path, flags, 0o600) //nolint:gosec // the provider names the path
}

// saveLogin writes the workspace's refreshed login back to the store, where the copy is still the
// store's account. A refusal is logged without a file's content and leaves the store as it was.
func (p *Provider) saveLogin(name v1alpha1.Name, spec v1alpha1.Spec, dataDir, seeded string) {
	e := p.engine(spec)
	if e == nil || e.Login == nil {
		return
	}
	p.loginMu.Lock()
	defer p.loginMu.Unlock()
	if err := writeBack(e.Login, dataDir, filepath.Join(".home", e.Login.Path), seeded); err != nil {
		p.log.Warn("the workspace's engine login was not written back to the store, the store is as it was", "workspace", name, "error", err)
	}
}
