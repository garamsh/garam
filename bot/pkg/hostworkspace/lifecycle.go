package hostworkspace

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// stopMargin is how long past a stop's grace the provider waits for the helper before it ends the
// workspace itself.
const stopMargin = 5 * time.Second

// process is one run of a workspace's sandbox.
type process struct {
	done   chan struct{}
	err    error // why it ended, read after done
	ready  atomic.Bool
	ending atomic.Bool // a stop or a delete ended it
	guest  *guestClient
	// runner is the process that runs it, nil for one that did not start, and made what it was made from.
	runner *runnerClient
	made   runnerMade
	// bot is the identity of the Bot the run was made for, empty where its record does not say.
	bot string
	// finishing is set for a run whose runner speaks a newer protocol: it ends by itself once its Bot's task
	// has, and until then nothing takes its place.
	finishing bool
	// untold is set for a run taken over whose runner did not say what it was made from, so that made names
	// none of the fetched files it may use.
	untold bool
	// hurried is set once the run is to end whatever its engine does.
	hurried atomic.Bool
	// asked is when its end was first asked for, written once under the provider's lock (ends).
	asked   time.Time
	retired sync.Once
}

// ends notes that the run's end is asked for. The provider's lock is held.
func (pr *process) ends() {
	if pr.asked.IsZero() {
		pr.asked = time.Now()
	}
	pr.ending.Store(true)
}

func (pr *process) alive() bool {
	select {
	case <-pr.done:
		return false
	default:
		return true
	}
}

// kill has the runner kill the sandbox, and kills the runner where it does not: the sandbox dies with it.
func (pr *process) kill() {
	pr.ending.Store(true)
	if !pr.alive() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerAnswers)
	defer cancel()
	if err := pr.runner.kill(ctx); err == nil {
		select {
		case <-pr.done:
			return
		case <-ctx.Done():
		}
	}
	pr.runner.process.kill()
	<-pr.done
}

// Create records the workspace and starts it (LIFE-1, LIFE-2).
func (p *Provider) Create(ctx context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (v1alpha1.Workspace, bool, error) {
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
	if spec.HomeOf != "" {
		if p.cfg.Logins == "" || profileOf(spec).Login == "" {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: a shared data volume without an engine folder of the workspace's own", v1alpha1.ErrUnsupported)
		}
		if spec.HomeOf == name {
			return v1alpha1.Workspace{}, false, fmt.Errorf("%w: a workspace's data volume is not another's", v1alpha1.ErrInvalid)
		}
	}
	if len(spec.GatewayHosts) > 0 {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: gateway hosts (GATE-1): the host sandbox does not forward them", v1alpha1.ErrUnsupported)
	}
	if p.unsandboxed(spec) && len(spec.Egress) > 0 {
		return v1alpha1.Workspace{}, false, fmt.Errorf("%w: a run with no sandbox enforces no egress rule", v1alpha1.ErrUnsupported)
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
	start := p.starts.of(string(name))
	if err := lockIn(ctx, start); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	defer start.Unlock()
	if p.finishes(name) {
		ws, err := p.Get(ctx, name)
		return ws, false, err
	}
	made, replaced, err := p.recordHeld(name, spec)
	if err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	if replaced != nil {
		if err := p.renewed(ctx, replaced); err != nil {
			return v1alpha1.Workspace{}, false, err
		}
		replaced.kill()
	}
	if err := p.run(name, false); err != nil {
		return v1alpha1.Workspace{}, false, err
	}
	ws, err := p.Get(ctx, name)

	return ws, made, err
}

// lockIn takes the lock, which another call may hold for as long as an engine renews, unless ctx ends first.
func lockIn(ctx context.Context, lock *sync.RWMutex) error {
	for !lock.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(renewalPoll):
		}
	}

	return nil
}

// retireLocked has the run end once its engine is not renewing its login, whether or not the caller that
// asks for it stays, and in any case by kill. p.mu is held.
func (p *Provider) retireLocked(run *process) {
	run.ends()
	run.retired.Do(func() {
		go func() {
			_ = p.renewed(context.Background(), run)
			run.kill()
		}()
	})
}

// recordHeld is record, which for a sharer holds off the removal of its home's
// data and refuses a home that is not there.
func (p *Provider) recordHeld(name v1alpha1.Name, spec v1alpha1.Spec) (bool, *process, error) {
	if spec.HomeOf == "" {
		return p.record(name, spec)
	}
	home := p.homes.of(string(spec.HomeOf))
	home.RLock()
	defer home.RUnlock()
	if err := p.homeThere(spec.HomeOf); err != nil {
		return false, nil, err
	}

	return p.record(name, spec)
}

// record records the workspace of spec, new or in place of another. It answers whether the workspace is
// new, and the run of a spec that was replaced, now or by an earlier call, which ends without its caller:
// whatever becomes of that caller, no start is on the replaced spec.
func (p *Provider) record(name v1alpha1.Name, spec v1alpha1.Spec) (bool, *process, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	switch {
	case err == nil && rec.Unmade:
		// Its folder is there, and nothing else of a workspace.
	case err == nil && v1alpha1.SameSpec(rec.Spec, spec):
		proc := p.live[name]
		switch {
		case proc == nil || !rec.Running:
			return false, nil, nil
		case p.outdated(proc):
			p.retireLocked(proc)
		case !proc.ending.Load():
			return false, nil, nil
		}
		return false, proc, nil
	case err == nil && !v1alpha1.SameData(rec.Spec, spec):
		return false, nil, fmt.Errorf("%w: workspace %s holds another data volume: %s", v1alpha1.ErrConflict, name, v1alpha1.DataDifference(rec.Spec, spec))
	case err == nil:
		// The workload is replaced and the workspace's folder kept (LIFE-7): its sandbox ends, and one
		// of the new spec starts where the workspace is meant to run.
		rec.Spec = spec
		if err := p.cfg.save(name, rec); err != nil {
			return false, nil, err
		}
		proc := p.live[name]
		if proc != nil {
			p.retireLocked(proc)
		}

		return false, proc, nil
	case !errors.Is(err, v1alpha1.ErrNotFound):
		return false, nil, err
	}
	if err := os.MkdirAll(filepath.Join(p.cfg.dir(name), "data"), 0o700); err != nil {
		return false, nil, err
	}

	return true, nil, p.cfg.save(name, record{Spec: spec, Running: true})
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
	start := p.starts.of(string(name))
	if err := lockIn(ctx, start); err != nil {
		return v1alpha1.Workspace{}, err
	}
	defer start.Unlock()
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	if err == nil && rec.Unmade {
		err = fmt.Errorf("%w: workspace %s", v1alpha1.ErrNotFound, name)
	}
	proc := p.live[name]
	p.mu.Unlock()
	if err != nil {
		return v1alpha1.Workspace{}, err
	}
	if proc != nil && proc.ending.Load() {
		select {
		case <-proc.done:
		case <-ctx.Done():
			return v1alpha1.Workspace{}, ctx.Err()
		}
	}
	if err := p.run(name, true); err != nil {
		return v1alpha1.Workspace{}, err
	}

	return p.Get(ctx, name)
}

// run starts the workspace where its record says it runs and it does not, and with want set first
// records that it is to run. A failure to start is the workspace's failure, which a read answers, not
// the caller's. The caller holds the workspace's lock of p.starts, and p.mu is released while its
// folders are made ready: a workspace stopped, or moved to another account, meanwhile is not started
// on what it was.
func (p *Provider) run(name v1alpha1.Name, want bool) error {
	// A move to the trash that was cut short is taken back before anything is made in its place.
	if err := p.restore(name); err != nil {
		return err
	}
	p.mu.Lock()
	shared, err := p.cfg.homeOf(name)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	if shared != "" {
		// Nothing is recorded as to run on a home that is not there; runOn
		// looks again under the lock the start keeps.
		home := p.homes.of(string(shared))
		home.RLock()
		err := p.homeThere(shared)
		home.RUnlock()
		if err != nil {
			return err
		}
	}
	for {
		spec, ok, err := p.toRun(name, want)
		if err != nil || !ok {
			return err
		}
		done, err := p.runOn(name, shared, spec, want)
		if err != nil || done {
			return err
		}
		want = false
	}
}

// toRun is the spec of the workspace where it is to run and does not.
func (p *Provider) toRun(name v1alpha1.Name, want bool) (v1alpha1.Spec, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return v1alpha1.Spec{}, false, err
	}
	if want && !rec.Running {
		rec.Running = true
		if err := p.cfg.save(name, rec); err != nil {
			return v1alpha1.Spec{}, false, err
		}
	}
	if proc := p.live[name]; proc != nil && proc.alive() {
		return v1alpha1.Spec{}, false, nil
	}

	if rec.Running {
		rec.Generation = Generation(rand.Text())
		if err := p.cfg.save(name, rec); err != nil {
			return v1alpha1.Spec{}, false, err
		}
	}

	return rec.Spec, rec.Running, nil
}

// runOn starts the workspace of spec, and answers false where its record is no longer of spec. No
// sign-in changes the account's login folder meanwhile, and for a sharer of
// shared nothing removes that home's data.
func (p *Provider) runOn(name, shared v1alpha1.Name, spec v1alpha1.Spec, want bool) (bool, error) {
	account := p.accounts.of(harnessOf(spec) + "/" + spec.Labels[LabelAccount])
	account.RLock()
	defer account.RUnlock()
	if shared != "" {
		if !p.unsandboxed(spec) {
			if err := p.readyHome(shared); err != nil {
				return false, err
			}
		}
		home := p.homes.of(string(shared))
		home.RLock()
		defer home.RUnlock()
		if err := p.homeThere(shared); err != nil {
			return false, err
		}
		if err := p.sharerStarts(shared, spec); err != nil {
			return false, err
		}
	}
	p.mu.Lock()
	rec, err := p.cfg.load(name)
	if err == nil && want && !rec.Running {
		// A sign-in that this start waited for stopped every workspace of the account.
		rec.Running = true
		err = p.cfg.save(name, rec)
	}
	// The run that ended is not this one's state.
	delete(p.live, name)
	p.mu.Unlock()
	if err != nil {
		return false, err
	}
	// Its start ends a runner of before that nobody took over, whose sandbox has the folders until then.
	release := p.release()
	limits := p.limitsOf(spec)
	runner, ready := p.startRunner(name, release)
	if ready == nil {
		// Once the runner of before has ended, which the limit of its
		// successor's unit could otherwise end.
		ready = p.limitUnit(name, boundOf(limits, spec), release)
	}
	if ready == nil {
		var unlock func()
		unlock, ready = p.layOut(name, spec)
		// The runner holds the login folder's lock itself once the workspace runs.
		defer unlock()
	}
	proc, launch, on, err := p.admit(name, spec, limits, release, runner, ready)
	if proc == nil || proc.runner == nil {
		if runner != nil {
			runner.close()
			runner.process.kill()
		}
		return on, err
	}
	p.begin(name, proc, launch)

	return true, nil
}

// admit makes the run that runner is to start the workspace's, where its record is still of spec and it is
// still to run: what stops the workspace from then on ends that run, started or not. With no runner, or with
// nothing it can start, the run has failed for ready or for the launch's error, and holds no runner. It
// answers what runOn does where there is no run.
func (p *Provider) admit(name v1alpha1.Name, spec v1alpha1.Spec, limits Limits, release release, runner *runnerClient, ready error) (*process, runnerLaunch, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	switch {
	case err != nil:
		return nil, runnerLaunch{}, false, err
	case p.closed:
		return nil, runnerLaunch{}, false, errors.New("the provider is closed")
	case !rec.Running:
		return nil, runnerLaunch{}, true, nil
	case !v1alpha1.SameSpec(rec.Spec, spec):
		return nil, runnerLaunch{}, false, nil
	}
	var launch runnerLaunch
	if ready == nil {
		launch, ready = p.launch(name, spec, limits, release)
	}
	proc := &process{done: make(chan struct{}), bot: p.cfg.principal(spec)}
	p.live[name] = proc
	if ready != nil {
		p.failed(name, proc, ready)
		return proc, runnerLaunch{}, true, nil
	}
	proc.runner, proc.made, proc.guest = runner, launch.runnerMade, newGuestClient(p.cfg.controlSocket(name))
	// Whether it holds turns is the runner's to say, which it has not yet (begin).
	proc.made.Turns = false

	return proc, launch, true, nil
}

// failed ends a run that did not start.
func (p *Provider) failed(name v1alpha1.Name, proc *process, err error) {
	if !proc.ending.Load() {
		p.log.Error("the workspace's sandbox did not start", "workspace", name, "error", err)
	}
	proc.err = err
	close(proc.done)
}

// Stop sets the workspace to stop and asks its helper to end every process it started, SIGTERM
// then, past grace, SIGKILL; past a margin beyond that, the provider ends the sandbox (LIFE-3). The
// workspace's folder stays.
//
// An engine that is renewing its login ends once it has.
func (p *Provider) Stop(_ context.Context, name v1alpha1.Name, grace time.Duration) (v1alpha1.Workspace, error) {
	return p.stop(name, grace, true)
}

// stop is Stop, which with renewed waits for a renewal of the workspace's engine.
func (p *Provider) stop(name v1alpha1.Name, grace time.Duration, renewed bool) (v1alpha1.Workspace, error) {
	return p.stopRun(name, nil, grace, renewed)
}

// stopRun is stop, which with only set does nothing where the workspace's run is another by now, and ends
// that run whether the workspace's record is read and written or not.
func (p *Provider) stopRun(name v1alpha1.Name, only *process, grace time.Duration, renewed bool) (v1alpha1.Workspace, error) {
	p.mu.Lock()
	if only != nil && p.live[name] != only {
		p.mu.Unlock()
		return v1alpha1.Workspace{}, nil
	}
	rec, err := p.cfg.load(name)
	if err == nil && rec.Running {
		rec.Running = false
		err = p.cfg.save(name, rec)
	}
	if err != nil && only == nil {
		p.mu.Unlock()
		return v1alpha1.Workspace{}, err
	}
	proc := p.live[name]
	var ws v1alpha1.Workspace
	if err == nil {
		ws = p.workspaceLocked(name, rec)
	}
	asked := proc != nil && proc.ending.Load()
	if proc != nil && proc.alive() {
		proc.ends()
	}
	p.mu.Unlock()
	if proc == nil || !proc.alive() {
		return ws, err
	}
	if !renewed {
		// A stop before this one may still wait for the engine.
		proc.hurried.Store(true)
	}
	if !asked {
		go func() {
			_ = p.renewed(context.Background(), proc)
			p.end(proc, grace)
		}()
	}
	return ws, err
}

// end stops a sandbox: the runner's stop, which kills it past grace and the margin, then the provider's own
// kill past another.
func (p *Provider) end(proc *process, grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), stopMargin)
	err := proc.runner.stop(ctx, grace)
	cancel()
	if err != nil {
		p.log.Debug("the runner took no stop; ending the sandbox", "error", err)
		proc.kill()
		return
	}
	select {
	case <-proc.done:
	case <-time.After(grace + 2*stopMargin):
		proc.kill()
	}
}

// Delete ends the workspace and removes its folder (LIFE-4). A name with no workspace is done. Where ctx
// ends while the workspace's engine renews its login, both are done without the caller.
func (p *Provider) Delete(ctx context.Context, name v1alpha1.Name) error {
	return p.delete(ctx, name, nil)
}

// delete is Delete, which with check removes nothing where it answers an
// error, asked while no start can come.
func (p *Provider) delete(ctx context.Context, name v1alpha1.Name, check func() error) error {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return err
	}
	start := p.starts.of(string(name))
	if err := lockIn(ctx, start); err != nil {
		return err
	}
	// No sharer starts on the data until it is gone.
	home := p.homes.of(string(name))
	if err := lockIn(ctx, home); err != nil {
		start.Unlock()
		return err
	}
	unlock := func() { home.Unlock(); start.Unlock() }
	err := p.unshared(name)
	if err == nil && check != nil {
		err = check()
	}
	if err != nil {
		unlock()
		return err
	}
	// A provider that comes after one that ended meanwhile finds that it is not to run.
	if err := p.recordStopped(name); err != nil && !errors.Is(err, v1alpha1.ErrNotFound) {
		p.log.Warn("a workspace that is deleted is not recorded as stopped", "workspace", name, "error", err)
	}
	p.mu.Lock()
	proc := p.live[name]
	if proc != nil {
		p.retireLocked(proc)
	}
	p.mu.Unlock()
	if proc != nil {
		if err := p.renewed(ctx, proc); err != nil {
			go func() {
				defer unlock()
				<-proc.done
				if err := p.remove(name); err != nil {
					p.log.Warn("a workspace was not removed", "workspace", name, "error", err)
				}
			}()

			return err
		}
		proc.kill()
	}
	defer unlock()

	return p.remove(name)
}

// remove removes the folder of a workspace whose run ended. The caller holds its lock of p.starts.
func (p *Provider) remove(name v1alpha1.Name) error {
	// A copy in hand is cancelled, so the removal does not wait it out.
	defer p.copies.remove(name)()
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.live, name)
	if err := removeFolder(p.cfg.dir(name)); err != nil {
		return fmt.Errorf("delete %s: %w", name, err)
	}

	return nil
}

// workspaceLocked answers the workspace from its record and its process. p.mu is held.
func (p *Provider) workspaceLocked(name v1alpha1.Name, rec record) v1alpha1.Workspace {
	ws := v1alpha1.Workspace{Name: name, Spec: redacted(rec.Spec)}
	proc := p.live[name]
	switch {
	case proc != nil && proc.finishing && proc.alive():
		ws.Status = v1alpha1.Status{Phase: v1alpha1.PhasePending, Reason: "a newer version of garam-bot runs the task in hand, and this one takes over once it has ended"}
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

// recordStopped records the workspace as one that is not to run.
func (p *Provider) recordStopped(name v1alpha1.Name) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil || !rec.Running {
		return err
	}
	rec.Running = false

	return p.cfg.save(name, rec)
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
