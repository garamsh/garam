package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// stopMargin is how long past a stop's grace the provider waits for the helper before it ends the
// workspace itself.
const stopMargin = 5 * time.Second

// maxLog is the size past which a workspace's log is begun anew at its next start.
const maxLog = 4 << 20

// process is one run of a workspace's sandbox.
type process struct {
	pid    int
	done   chan struct{}
	err    error // why it ended, read after done
	ready  atomic.Bool
	ending atomic.Bool // a stop or a delete ended it
	guest  *guestClient
}

func (pr *process) alive() bool {
	select {
	case <-pr.done:
		return false
	default:
		return true
	}
}

// kill ends the sandbox's outer process group; each stage dies with its parent, and the PID
// namespace with its first process, so nothing of the workspace outlives it. A run that has ended is
// not signalled: its number may be another's now, and one that never started has the number 0, which
// names the provider's own group.
func (pr *process) kill() {
	pr.ending.Store(true)
	if !pr.alive() {
		return
	}
	_ = syscall.Kill(-pr.pid, syscall.SIGKILL)
	<-pr.done
}

// Create records the workspace and starts it (LIFE-1, LIFE-2).
func (p *Provider) Create(_ context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if err := spec.CheckHost(); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if len(spec.SecretBindings) > 0 {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: secret bindings: the host sandbox has no egress gateway (GATE-2)", v1alpha1.ErrUnsupported)
	}
	if spec.FromSnapshot != "" {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: the host sandbox takes no snapshot", v1alpha1.ErrUnsupported)
	}
	if len(spec.GatewayHosts) > 0 {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: gateway hosts (GATE-1): the host sandbox does not forward them", v1alpha1.ErrUnsupported)
	}
	if p.cfg.Unsandboxed && len(spec.Egress) > 0 {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: developer mode enforces no egress rule", v1alpha1.ErrUnsupported)
	}
	for _, d := range spec.SocketDirs {
		if !filepath.IsAbs(d.Host) || filepath.Clean(d.Host) != d.Host || d.Host == "/" {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: socket directory %q is not a clean absolute path below the root", v1alpha1.ErrInvalid, d.Host)
		}
		if other, ok := p.cfg.otherPrincipalsPath(d.Host); ok {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: socket directory %q holds or lies in %q, where other bots' folders are", v1alpha1.ErrInvalid, d.Host, other)
		}
	}
	if harness := spec.Labels[HarnessLabel]; harness != "" {
		if _, ok := p.cfg.Engines[harness]; !ok {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: the host sandbox has no adapter for the harness %q", v1alpha1.ErrUnsupported, harness)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	switch {
	case err == nil && v1alpha1.SameSpec(rec.Spec, spec):
		return p.workspaceLocked(name, rec), false, nil
	case err == nil && !v1alpha1.SameData(rec.Spec, spec):
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: workspace %s holds another data volume: %s", v1alpha1.ErrConflict, name, v1alpha1.DataDifference(rec.Spec, spec))
	case err == nil:
		// The workload is replaced and the workspace's folder kept (LIFE-7): its sandbox ends, and one
		// of the new spec starts where the workspace is meant to run.
		if proc := p.live[name]; proc != nil {
			proc.kill()
			delete(p.live, name)
		}
		rec.Spec = spec
		if err := p.cfg.save(name, rec); err != nil {
			return v1alpha1.Workspace{}, false, err
		}
		if rec.Running {
			p.launchLocked(name, rec.Spec)
		}

		return p.workspaceLocked(name, rec), false, nil
	case !errors.Is(err, v1alpha1.ErrNotFound):
		return v1alpha1.Workspace{}, false, err
	}
	if err := os.MkdirAll(filepath.Join(p.cfg.dir(name), "data"), 0o700); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	rec = record{Spec: spec, Running: true}
	if err := p.cfg.save(name, rec); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	p.launchLocked(name, rec.Spec)

	return p.workspaceLocked(name, rec), true, nil
}

// Get answers the workspace as last learned (LIFE-2, LIFE-5).
func (p *Provider) Get(_ context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return v1alpha1.Workspace{}, err
	}

	return p.workspaceLocked(name, rec), nil
}

// List answers every workspace of the place, ordered by name.
func (p *Provider) List(context.Context) ([]v1alpha1.Workspace, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	names, err := p.cfg.names()
	if err != nil {
		return nil, err
	}
	out := make([]v1alpha1.Workspace, 0, len(names))
	for _, name := range names {
		rec, err := p.cfg.load(name)
		if errors.Is(err, v1alpha1.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, p.workspaceLocked(name, rec))
	}

	return out, nil
}

// Start sets the workspace to run and starts it when it does not (LIFE-3). A workspace still
// stopping is started once it has stopped.
func (p *Provider) Start(ctx context.Context, name v1alpha1.Name) (v1alpha1.Workspace, error) {
	for {
		p.mu.Lock()
		rec, err := p.cfg.load(name)
		if err != nil {
			p.mu.Unlock()
			return v1alpha1.Workspace{}, err
		}
		if !rec.Running {
			rec.Running = true
			if err := p.cfg.save(name, rec); err != nil {
				p.mu.Unlock()
				return v1alpha1.Workspace{}, err
			}
		}
		proc := p.live[name]
		if proc == nil || !proc.alive() {
			p.launchLocked(name, rec.Spec)
			ws := p.workspaceLocked(name, rec)
			p.mu.Unlock()
			return ws, nil
		}
		if !proc.ending.Load() {
			ws := p.workspaceLocked(name, rec)
			p.mu.Unlock()
			return ws, nil
		}
		p.mu.Unlock()
		select {
		case <-proc.done:
		case <-ctx.Done():
			return v1alpha1.Workspace{}, ctx.Err()
		}
	}
}

// Stop sets the workspace to stop and asks its helper to end every process it started, SIGTERM
// then, past grace, SIGKILL; past a margin beyond that, the provider ends the sandbox (LIFE-3). The
// workspace's folder stays.
func (p *Provider) Stop(_ context.Context, name v1alpha1.Name, grace time.Duration) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	if err != nil {
		p.mu.Unlock()
		return v1alpha1.Workspace{}, err
	}
	if rec.Running {
		rec.Running = false
		if err := p.cfg.save(name, rec); err != nil {
			p.mu.Unlock()
			return v1alpha1.Workspace{}, err
		}
	}
	proc := p.live[name]
	ws := p.workspaceLocked(name, rec)
	p.mu.Unlock()
	if proc != nil && proc.alive() && !proc.ending.Swap(true) {
		go p.end(proc, grace)
	}
	return ws, nil
}

// end stops a sandbox: the helper's stop, then the provider's kill past grace and the margin.
func (p *Provider) end(proc *process, grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), stopMargin)
	err := proc.guest.stop(ctx, grace)
	cancel()
	if err != nil {
		p.log.Debug("the helper took no stop; ending the sandbox", "error", err)
		proc.kill()
		return
	}
	select {
	case <-proc.done:
	case <-time.After(grace + stopMargin):
		proc.kill()
	}
}

// Delete ends the workspace and removes its folder (LIFE-4). A name with no workspace is done.
func (p *Provider) Delete(_ context.Context, name v1alpha1.Name) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if proc := p.live[name]; proc != nil {
		proc.kill()
		delete(p.live, name)
	}
	if err := os.RemoveAll(p.cfg.dir(name)); err != nil {
		return fmt.Errorf("delete %s: %w", name, err)
	}

	return nil
}

// workspaceLocked answers the workspace from its record and its process. p.mu is held.
func (p *Provider) workspaceLocked(name v1alpha1.Name, rec record) v1alpha1.Workspace {
	ws := v1alpha1.Workspace{Name: name, Spec: redacted(rec.Spec)}
	proc := p.live[name]
	switch {
	case rec.Running && proc == nil:
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "starting"}
	case rec.Running && !proc.alive() && !proc.ending.Load():
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhaseFailed, Reason: fmt.Sprintf("the workspace ended: %v; its log is %s", proc.err, filepath.Join(p.cfg.dir(name), "log"))}
	case rec.Running && proc.alive() && proc.ready.Load() && !proc.ending.Load():
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhaseRunning}
	case rec.Running:
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "starting"}
	case proc != nil && proc.alive():
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhaseStopping}
	default:
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhaseStopped}
	}

	return ws
}

// resume starts every workspace recorded as running, as a provider made anew finds them.
func (p *Provider) resume() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	names, err := p.cfg.names()
	if err != nil {
		return fmt.Errorf("hostworkspace: %w", err)
	}
	for _, name := range names {
		rec, err := p.cfg.load(name)
		if err != nil {
			p.log.Warn("a workspace's record cannot be read", "workspace", name, "error", err)
			continue
		}
		if rec.Running {
			p.launchLocked(name, rec.Spec)
		}
	}

	return nil
}

// launchLocked starts the workspace's sandbox. A failure to start is the workspace's failure, which
// a read answers, not the caller's. p.mu is held.
func (p *Provider) launchLocked(name v1alpha1.Name, spec v1alpha1.Spec) {
	proc, err := p.launch(name, spec)
	if err != nil {
		p.log.Error("the workspace's sandbox did not start", "workspace", name, "error", err)
		proc = &process{done: make(chan struct{}), err: err}
		close(proc.done)
	}
	p.live[name] = proc
}

// running returns the workspace's spec and process when it runs, ErrNotRunning when it does not
// (RUN-1).
func (p *Provider) running(name v1alpha1.Name) (v1alpha1.Spec, *process, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return v1alpha1.Spec{}, nil, err
	}
	ws := p.workspaceLocked(name, rec)
	if ws.Status.Phase != v1alpha1.PhaseRunning {
		return v1alpha1.Spec{}, nil, fmt.Errorf("%w: %s is %s", v1alpha1.ErrNotRunning, name, ws.Status.Phase)
	}

	return rec.Spec, p.live[name], nil
}
