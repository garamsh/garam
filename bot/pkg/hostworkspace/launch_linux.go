package hostworkspace

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// supported reports whether the host can run the sandbox: Linux can.
func supported() error { return nil }

// layOut makes the workspace's folders ready for a run of spec. It is called with p.mu released, since
// a Bot that filled a folder makes it take long, and by one caller at a time for a workspace.
// The function it answers is never nil, and is called once the run ended.
func (p *Provider) layOut(name v1alpha1.Name, spec v1alpha1.Spec) (func(), error) {
	unused := func() {}
	l := p.layout(name, p.sendsOut(spec))
	dir := p.cfg.dir(name)
	if err := os.RemoveAll(filepath.Join(dir, "scratch")); err != nil {
		return unused, err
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
	if p.cfg.Logins == "" {
		return unused, nil
	}

	return p.readyFolders(spec, l)
}

// launch starts one run of the workspace's sandbox: its scratch folders made anew, the helper's
// socket, the egress proxy where the workspace sends out, and the sandbox's process, which dies with
// the provider's.
func (p *Provider) launch(name v1alpha1.Name, spec v1alpha1.Spec) (*process, error) {
	l := p.layout(name, p.sendsOut(spec))
	dir := p.cfg.dir(name)
	sb := p.sandbox(name, spec, l)
	if sb.err != nil {
		return nil, sb.err
	}
	if err := p.confinable(spec, sb); err != nil {
		return nil, err
	}
	if err := writePlaceholders(filepath.Join(dir, placeholdersFile), sb.placeholders); err != nil {
		return nil, err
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
		removePlaceholders(sb.placeholders)
		_ = os.Remove(filepath.Join(dir, placeholdersFile))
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
		rules.login = sb.loginHosts
		if account := profileOf(spec).Account; account != nil && sb.login != "" {
			rules.renewing = p.renewing(*account, name, sb.login)
		}
		if bot := p.gatewayBot(spec); bot != "" {
			trust, err := newGatewayTrust(l.egress, p.cfg.EgressGateway, bot, hostRoots(hostRootFiles))
			if err != nil {
				cleanup()
				return nil, fmt.Errorf("the egress gateway's CA: %w", err)
			}
			rules.gateway = &gatewayRoute{dir: p.cfg.EgressGateway, bot: bot, trust: trust}
			sb.trust = trust != nil
		}
		if egress, err = startEgress(filepath.Join(l.egress, egressSocketName), rules, p.log.With("workspace", name), p.network); err != nil {
			cleanup()
			return nil, fmt.Errorf("the egress proxy: %w", err)
		}
	}

	argv := p.bubblewrap.args(sb)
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
		close(proc.done)
	}()
	if err := <-started; err != nil {
		cleanup()
		return nil, fmt.Errorf("start the sandbox: %w", err)
	}
	go p.awaitReady(name, proc)

	return proc, nil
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
