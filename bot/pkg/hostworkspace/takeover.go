package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/botsession"
)

// resume takes over the workspaces whose runners run on since a provider before (StartRunner), and starts
// every other one recorded as running. A place of engine accounts' login folders starts none by itself: its
// caller first sees that the login is there and is the account's, and starts each (bot ADR 0109), so each
// that does not run is recorded as stopped. So does one of workspaces with no sandbox, whose caller first
// sees that the workspace's Bot requires none.
func (p *Provider) resume() error {
	names, err := p.cfg.names()
	if err != nil {
		return fmt.Errorf("hostworkspace: %w", err)
	}
	started := p.cfg.Logins == ""
	start := func(name v1alpha1.Name) {
		begin := func() error { return p.recordStopped(name) }
		// One made with no sandbox starts again only when it is asked for, on the spec its Bot then has.
		if rec, err := p.cfg.load(name); started && (err != nil || !asksOpen(rec.Spec)) {
			lock := p.starts.of(string(name))
			lock.Lock()
			defer lock.Unlock()
			begin = func() error { return p.run(name, false) }
		}
		if err := begin(); err != nil {
			p.log.Warn("a workspace's record cannot be read", "workspace", name, "error", err)
		}
	}
	// A runner that stands still keeps none of the others waiting.
	var taken sync.WaitGroup
	fresh := make([]bool, len(names))
	for i, name := range names {
		taken.Go(func() {
			run := p.takeOver(name)
			p.cfg.Progress()
			switch {
			case run == nil || !run.alive():
				fresh[i] = true
			case !run.finishing && !run.ending.Load():
			case !started:
				fresh[i] = true
			default:
				go func() {
					<-run.done
					start(name)
				}()
			}
		})
	}
	taken.Wait()
	for i, name := range names {
		if fresh[i] {
			start(name)
			p.cfg.Progress()
		}
	}

	return nil
}

// takeOver makes the run of the workspace's runner of before this provider's own, and answers it, nil where
// there is none. A run that is not of the workspace's record, that cannot be asked, that has a sandbox
// mode where the place is not, or the other way round, or that was given a login its engine gives no
// workspace ends, and any other of a newer protocol is asked to finish.
func (p *Provider) takeOver(name v1alpha1.Name) *process {
	if p.cfg.StartRunner == nil {
		return nil
	}
	dir := p.cfg.runnerDir(name)
	var d net.Dialer
	ctx, cancel := context.WithTimeout(context.Background(), runnerAnswers)
	defer cancel()
	conn, err := d.DialContext(ctx, "unix", filepath.Join(dir, runnerSocketName))
	if err != nil {
		return nil // nobody listens
	}
	defer conn.Close()
	log := p.log.With("workspace", name)
	runner := newRunnerClient(dir, runnerProcess{})
	rec, why := p.cfg.load(name)
	bot := ""
	if why == nil {
		bot = rec.Spec.Labels[LabelBotUID]
	}
	// Asked before the runner is taken, which one that ends refuses. What does not answer has the sandbox
	// its record asks for, and none where there is no record to say.
	var version runnerVersion
	answered := runner.ask(ctx, http.MethodGet, runnerVersionPath, nil, nil, &version)
	open := version.Unsandboxed
	if answered != nil {
		open = why != nil || asksOpen(rec.Spec)
	}
	if runner.process, err = runnerOf(conn, func() error { return nil }); err != nil {
		log.Error("a workspace's runner cannot be held; it ends by itself", "error", err)
		if open {
			p.mu.Lock()
			p.unheld = append(p.unheld, unheldRun{bot: bot, until: time.Now().Add(runnerEnds)})
			p.mu.Unlock()
		}
		return nil
	}
	run := &process{done: make(chan struct{}), runner: runner, guest: newGuestClient(p.cfg.controlSocket(name)), bot: bot}
	run.made.Unsandboxed = open
	// Until the runner says what it was made from, which one of another protocol never does.
	run.untold = true
	p.mu.Lock()
	p.live[name] = run
	p.mu.Unlock()
	withheld := why == nil && rec.Spec.Labels[LabelAccount] != "" && profileOf(rec.Spec).KeyOnly()
	err = runner.take(ctx)
	if errors.Is(err, errRunnerEnds) {
		log.Info("the workspace's runner is ending; the workspace starts anew once it has")
		p.awaitEnd(run, name)
		return run
	}
	if err == nil {
		err = answered
	}
	if err == nil && !speaks(version.Protocol) {
		if version.Unsandboxed != p.unsandboxed(rec.Spec) || withheld {
			log.Warn(endsAt(withheld), "sandbox", !version.Unsandboxed)
			run.runner.process.tell()
			p.awaitEnd(run, name)
			return run
		}
		return p.haveFinish(ctx, name, run, version.Protocol)
	}
	var state runnerState
	if err == nil {
		state, err = runner.state(ctx)
	}
	if err == nil && (state.PID == 0 || state.Workspace != name) {
		err = fmt.Errorf("it runs %q", state.Workspace)
	}
	// What a runner that does not say was made from stays as it was taken to be.
	if err == nil {
		p.mu.Lock()
		run.made, run.untold = state.runnerMade, false
		p.mu.Unlock()
	}
	go p.follow(run, p.leftovers(name))
	switch {
	case err != nil:
		log.Error("a workspace's runner cannot be taken over; it ends", "error", err)
	case why != nil:
	case state.Unsandboxed != p.unsandboxed(rec.Spec) || withheld:
		// With no sandbox it has the PC's files open to it for as long as it runs, and in one, its Bot may be
		// one that this place runs no more. One given a login its engine gives none ends too, as its mounts
		// are those of its start.
		log.Warn(endsAt(withheld), "sandbox", !state.Unsandboxed)
		p.mu.Lock()
		run.ends()
		p.mu.Unlock()
		p.end(run, 0)
		return run
	case !rec.Running || state.Spec != digest(rec.Spec):
		// The provider before was replacing or stopping it.
	default:
		if err = p.hold(ctx, name, run, rec.Spec); err == nil {
			log.Info("the workspace runs on", "pid", state.PID)
			return run
		}
		log.Error("a workspace cannot be held to the place's rules; it ends", "error", err)
	}
	p.mu.Lock()
	p.retireLocked(run)
	p.mu.Unlock()

	return run
}

// endsAt is why a run ends as it is taken over: a login withheld from its engine, or a changed sandbox.
func endsAt(withheld bool) string {
	if withheld {
		return "the workspace was given a login that its engine gives no workspace; it ends"
	}

	return "whether the workspace has a sandbox changed; it ends"
}

// leftovers names what a run of the workspace that another provider began leaves on the host.
func (p *Provider) leftovers(name v1alpha1.Name) runnerLaunch {
	placeholders := filepath.Join(p.cfg.dir(name), placeholdersFile)

	return runnerLaunch{
		Guest:            hostText(p.cfg.controlSocket(name)),
		PlaceholdersFile: hostText(placeholders),
		Placeholders:     readPlaceholders(placeholders),
		Egress:           &runnerEgress{Dir: hostText(p.cfg.egressDir(name))},
	}
}

// runnerEnds bounds the end of a runner that ends by itself, longer than it waits for its engine to renew the
// login, reads the end of the last task and its sandbox then takes to end.
const runnerEnds = renewalWait + taskEndWait + leaseGrace + 4*stopMargin

// awaitEnd has the run over once its runner, which ends by itself, has. Its engine renews no login any more.
func (p *Provider) awaitEnd(run *process, name v1alpha1.Name) {
	p.mu.Lock()
	run.ends()
	p.mu.Unlock()
	left := p.leftovers(name)
	go func() {
		select {
		case <-run.runner.process.gone:
		case <-time.After(runnerEnds):
			p.log.Warn("a workspace's runner did not end; it is killed", "workspace", name)
			run.runner.process.kill()
			<-run.runner.process.gone
		}
		awaitSandbox(string(left.Guest))
		left.removeLeftovers()
		close(run.done)
	}()
}

// hold has a run taken over go on, on a network no wider than the place gives a run of spec now.
func (p *Provider) hold(ctx context.Context, name v1alpha1.Name, run *process, spec v1alpha1.Spec) error {
	if !run.made.Unsandboxed {
		if err := run.runner.narrow(ctx, newEgressRules(spec.Egress, p.cfg.PublicNetwork).told()); err != nil {
			return err
		}
	}
	if run.guest.ready(ctx) == nil {
		run.ready.Store(true)
		return nil
	}
	go p.awaitReady(name, run)

	return nil
}

// haveFinish asks a runner of a protocol this provider does not speak to end once its Bot's task has. It
// goes on under its own rules, on the lease this provider holds.
func (p *Provider) haveFinish(ctx context.Context, name v1alpha1.Name, run *process, protocol int) *process {
	p.mu.Lock()
	run.finishing = true
	p.mu.Unlock()
	go func() {
		<-run.runner.process.gone
		run.runner.close()
		run.ending.Store(true) // as it was meant to: it did not fail
		close(run.done)
	}()
	p.log.Warn("a workspace's runner is of another version of garam-bot; the Bot's messages wait until its task in hand has ended",
		"workspace", name, "protocol", protocol)
	if err := run.runner.finish(ctx); err != nil {
		p.log.Error("the runner of another version takes no finish; it ends", "workspace", name, "error", err)
		run.runner.process.kill()
	}

	return run
}

// finishes reports whether a runner this provider does not speak to still runs the workspace.
func (p *Provider) finishes(name v1alpha1.Name) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	run := p.live[name]

	return run != nil && run.finishing && run.alive()
}

// outdated reports whether the run is of another version of the program, of a place that decided its
// sandbox otherwise, or of an engine the place has since fetched anew.
func (p *Provider) outdated(run *process) bool {
	return run.runner != nil && run.alive() && (run.made.Version != p.release().version || run.made.Settings != p.settings ||
		p.refetched(run.made.Programs))
}

// refetched reports whether the place has another file than was of any of programs.
func (p *Provider) refetched(programs map[string]string) bool {
	for program, file := range programs {
		if p.cfg.Fetched == nil {
			return true
		}
		// A script's runner is in the script's folder, so it changes with it.
		if now, _ := p.cfg.Fetched(program); now != file {
			return true
		}
	}

	return false
}

// Replaces reports whether a Create of spec would end a run of the workspace that goes on: the workspace is
// of another spec, of another version of the program, or of a place that decided its sandbox otherwise.
func (p *Provider) Replaces(_ context.Context, name v1alpha1.Name, spec v1alpha1.Spec) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rec, err := p.cfg.load(name)
	if err != nil {
		return false, err
	}
	run := p.live[name]

	return run != nil && rec.Running && run.alive() && !run.finishing && !run.ending.Load() &&
		(!v1alpha1.SameSpec(rec.Spec, spec) || p.outdated(run)), nil
}

// Version is the version of the program that runs the workspace, empty where a runner of its own does not.
func (p *Provider) Version(name v1alpha1.Name) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	run := p.live[name]
	if run == nil || run.runner == nil || !run.alive() {
		return ""
	}

	return run.made.Version
}

// Work is what the workspace's adapter does for its Bot: none in a workspace that does not run.
func (p *Provider) Work(ctx context.Context, name v1alpha1.Name) botsession.Work {
	_, run, err := p.running(name)
	if err != nil {
		return botsession.None
	}

	return run.guest.work(ctx)
}

// Narrow holds the running workspace to rules at once, beside those it was made with, and closes its
// connections that they do not allow. Its engine's login and the PC's egress gateway stay in reach.
func (p *Provider) Narrow(ctx context.Context, name v1alpha1.Name, rules []v1alpha1.EgressRule) error {
	_, run, err := p.running(name)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, runnerAnswers)
	defer cancel()

	return run.runner.narrow(ctx, runnerEgressRules{Rules: rules})
}
