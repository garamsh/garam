package hostworkspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// supported reports whether the host can run the sandbox: Linux can.
func supported() error { return nil }

// removeFolder removes dir and all below it, whatever access a Bot left on a
// folder there, and follows no link.
func removeFolder(dir string) error { return guest.TakeOut(dir) }

// layOut makes the workspace's folders ready for a run of spec. It is called with p.mu released, since
// a Bot that filled a folder makes it take long, and by one caller at a time for a workspace.
// The function it answers is never nil, and is called once the workspace runs or did not start.
func (p *Provider) layOut(name v1alpha1.Name, spec v1alpha1.Spec) (func(), error) {
	unused := func() {}
	l := p.layout(name, p.sendsOut(spec))
	if l.err != nil {
		return unused, l.err
	}
	dir := p.cfg.dir(name)
	// What cannot be removed of the last run's stays: a workspace one folder
	// kept from starting would never start again.
	if err := guest.TakeOut(filepath.Join(dir, "scratch")); err != nil {
		p.log.Warn("not all of what the last run left is removed", "workspace", name, "error", err)
	}
	for _, d := range []string{l.data, l.tmp, filepath.Join(l.run, filepath.Base(agentRunDir))} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return unused, err
		}
	}
	// A run that ended without its cleanup, such as with the provider killed, left the mount points
	// of its missing configuration entries on the host.
	removePlaceholders(readPlaceholders(filepath.Join(dir, placeholdersFile)))
	if err := emptyEntries(l.empty); err != nil {
		return unused, err
	}
	// A sharer's repository is its home's, which readyHome saw to.
	if l.shares == "" {
		if err := p.readyWork(name, spec, l); err != nil {
			return unused, err
		}
	}
	if p.cfg.Logins == "" {
		return unused, nil
	}

	return p.readyFolders(spec, l)
}

// startRunner starts the runner of the workspace's next run and takes its lease. It holds nothing yet.
func (p *Provider) startRunner(name v1alpha1.Name, release release) (*runnerClient, error) {
	dir := p.cfg.runnerDir(name)
	ctx, cancel := context.WithTimeout(context.Background(), runnerStarts)
	defer cancel()
	if p.cfg.StartRunner != nil {
		return startUnit(ctx, dir, release.version, p.cfg.StartRunner)
	}
	if err := emptyRunnerDir(dir); err != nil {
		return nil, err
	}
	process, err := p.spawn(p.cfg.RunnerArgs, dir)
	if err != nil {
		return nil, err
	}
	runner, err := connectRunner(ctx, dir, process)
	if err != nil {
		process.kill()
		return nil, err
	}

	return runner, nil
}

// limitUnit holds the unit of the workspace's next runner to what its Bot
// has of this PC. Its error is why the workspace is not to start, which it
// is not only where limits are required. p.mu is not held.
func (p *Provider) limitUnit(name v1alpha1.Name, bot Bound, release release) error {
	if !p.limited(release) || p.cfg.LimitUnit == nil {
		if p.cfg.LimitsRequired {
			return errUnlimited
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), runnerStarts)
	defer cancel()
	if err := p.cfg.LimitUnit(ctx, p.cfg.runnerID(name), bot); err != nil {
		if p.cfg.LimitsRequired {
			return fmt.Errorf("%w: %w", errUnlimited, err)
		}
		p.log.Warn("the workspace's unit has no limit", "workspace", name, "error", err)
	}

	return nil
}

// errUnlimited is a workspace that would run with no limit where one is
// required.
var errUnlimited = errors.New("no limit holds the workspace's memory and CPU, and none starts without")

// launch is what a run of the workspace's sandbox is, of the files of release, for its runner to start. p.mu is held.
func (p *Provider) launch(name v1alpha1.Name, spec v1alpha1.Spec, limits Limits, release release) (runnerLaunch, error) {
	l := p.layout(name, p.sendsOut(spec))
	dir := p.cfg.dir(name)
	sb := p.sandbox(name, spec, l, release)
	if asksOpen(spec) && !sb.unsandboxed {
		return runnerLaunch{}, errIsolated
	}
	if sb.err != nil {
		return runnerLaunch{}, sb.err
	}
	if err := p.confinable(spec, sb); err != nil {
		return runnerLaunch{}, err
	}
	launch := runnerLaunch{
		Workspace:        name,
		runnerMade:       runnerMade{Spec: digest(spec), Settings: p.settings, Version: release.version, Unsandboxed: sb.unsandboxed, Programs: sb.programs, Turns: true},
		Guest:            hostText(l.control),
		Log:              hostText(filepath.Join(dir, "log")),
		Placeholders:     sb.placeholders,
		PlaceholdersFile: hostText(filepath.Join(dir, placeholdersFile)),
		TaskEnd:          hostText(filepath.Join(dir, taskEndFile)),
		MemoryStops:      hostText(filepath.Join(dir, memoryStopsFile)),
	}
	if sb.login != "" {
		launch.LoginLock = hostText(loginLock(sb.login))
	}
	if l.egress != "" {
		launch.Egress = p.egress(name, spec, sb, l.egress)
		sb.trust = launch.Egress.GatewayBot != "" && len(hostRoots(hostRootFiles)) > 0
	}
	launch.Argv, launch.Options = p.bubblewrap.of(release).unseen(sb, optionsFD)
	if p.grouped(spec, release) {
		launch.Groups = &runnerGroups{
			Conversation: limits.Conversation, Command: limits.Command.Memory, CommandCPUs: limits.Command.CPUs,
			Big: limits.Big.Memory, BigCPUs: limits.Big.CPUs, Room: hostText(p.cfg.Room),
		}
		// What the sandbox is shown, whether or not its runner listens
		// there.
		if err := os.MkdirAll(filepath.Join(p.cfg.runnerDir(name), moveDirName), 0o700); err != nil {
			return runnerLaunch{}, err
		}
	}

	return launch, writePlaceholders(string(launch.PlaceholdersFile), sb.placeholders)
}

// begin has the run's runner start it. A run that does not start has ended. p.mu is not held: a runner may
// take long, and the place's other workspaces are answered meanwhile.
func (p *Provider) begin(name v1alpha1.Name, proc *process, launch runnerLaunch) {
	ctx, cancel := context.WithTimeout(context.Background(), runnerStarts)
	defer cancel()
	state, err := proc.runner.start(ctx, launch)
	if proc.runner.left() {
		return
	}
	if err != nil {
		proc.runner.close()
		proc.runner.process.kill()
		<-proc.runner.process.gone
		// Its answer may have come too late alone, its sandbox on the way.
		awaitSandbox(string(launch.Guest))
		launch.removeLeftovers()
		p.failed(name, proc, err)
		return
	}
	// A runner of an earlier program answers without it, having dropped what it did not know.
	p.mu.Lock()
	proc.made.Turns = state.Turns
	p.mu.Unlock()
	go p.follow(proc, launch)
	go p.awaitReady(name, proc)
}

// egress is what a workspace of spec, whose sandbox is sb, reaches through the proxy at dir.
func (p *Provider) egress(name v1alpha1.Name, spec v1alpha1.Spec, sb sandboxSpec, dir string) *runnerEgress {
	rules := newEgressRules(spec.Egress, p.cfg.PublicNetwork)
	e := &runnerEgress{
		runnerEgressRules: runnerEgressRules{Rules: rules.rules, Public: rules.public},
		Dir:               hostText(dir),
		Any:               sb.unsandboxed,
		Login:             sb.loginHosts,
		PCTold:            pcaddress.FromEnvironment().Set(),
		Turns:             hostText(TurnDir(p.cfg.StateDir, spec.Labels[LabelBotUID])),
	}
	if account := profileOf(spec).Account.kept(sb.login); account != nil && sb.login != "" {
		renews := p.renewing(*account, name, sb.login)
		e.RenewsAt, e.LoginFile, e.RenewsUnder, e.RenewsWithin = renews.host, hostText(renews.file), hostText(renews.lock), renews.within
	}
	if bot := p.gatewayBot(spec); bot != "" {
		e.GatewayDir, e.GatewayBot = hostText(p.cfg.EgressGateway), bot
	}

	return e
}

// follow notes the end of the run. A runner that ended without a word took its sandbox with it: what it left
// on the host is then removed here.
func (p *Provider) follow(proc *process, launch runnerLaunch) {
	state, err := proc.runner.wait()
	if proc.runner.left() {
		return
	}
	proc.runner.close()
	if err == nil {
		// Another is started in its place once it is gone.
		select {
		case <-proc.runner.process.gone:
		case <-time.After(2 * runnerAnswers):
		}
	}
	proc.runner.process.kill()
	<-proc.runner.process.gone
	switch {
	case err != nil:
		awaitSandbox(string(launch.Guest))
		launch.removeLeftovers()
		proc.err = errors.New("its runner ended")
	case state.Error != "":
		proc.err = errors.New(state.Error)
	}
	close(proc.done)
}

// awaitSandbox waits, no longer than runnerAnswers, until nothing of the killed sandbox whose helper's socket
// is guest works on the host's files: what lays them out, and then its helper, hold the socket's listener.
func awaitSandbox(guest string) {
	for end := time.Now().Add(runnerAnswers); time.Now().Before(end); time.Sleep(lockPoll) {
		conn, err := net.DialTimeout("unix", guest, runnerAnswers)
		if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err == nil {
			_ = conn.Close()
		}
	}
}

// changeTime is when the file was last written, replaced or renamed, which no program can set.
func changeTime(info fs.FileInfo) time.Time {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return time.Time{}
	}

	return time.Unix(stat.Ctim.Unix())
}

// placeholdersFile is where a run records the mount points of its missing configuration entries,
// one host path a line, so that the next run removes those a killed provider left.
const placeholdersFile = "placeholders"

func readPlaceholders(path string) []string {
	raw, err := os.ReadFile(path) //nolint:gosec // the provider names the path
	if err != nil {
		return nil
	}

	return strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\n' })
}

func writePlaceholders(path string, paths []string) error {
	if len(paths) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}

	return os.WriteFile(path, []byte(strings.Join(paths, "\n")+"\n"), 0o600)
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
		case <-proc.runner.here.Done():
			return
		case <-tick.C:
		}
	}
}
