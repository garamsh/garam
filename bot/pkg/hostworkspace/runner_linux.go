package hostworkspace

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	daemonv1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/botsession"
	"github.com/garamsh/garam/bot/internal/hostnet"
)

const (
	// runnerLease is how long a runner goes on with nobody on its lease, by a clock that stands still while
	// the PC sleeps: longer than a place's restart.
	runnerLease = 2 * time.Minute
	// sandboxOutputDelay is how long the output of a sandbox that ended is still copied to its log.
	sandboxOutputDelay = time.Second
)

// RunnerMain is the program of a workspace's runner, which garam-bot runs under the verb the provider's
// Config.RunnerArgs name. args name its folder, --dir. It answers the exit code once the sandbox it was
// given ended and its caller knows, nobody held its lease, or it was told to end by SIGTERM. In the last two
// the sandbox ends first, once its engine is not renewing its login.
func RunnerMain(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("runner", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "the runner's folder, made by its caller and its account's alone")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	if err := newRunner(log).serve(ctx, *dir); err != nil {
		log.Error("the workspace's runner ended", "error", err)
		return 1
	}

	return 0
}

// runner runs the sandbox of one workspace for whoever holds its lease: its process, its egress proxy, its
// log and the lock of the login folder it runs on. The sandbox dies with it.
type runner struct {
	log     *slog.Logger
	network hostnet.Net
	// lease and renewalWait are the constants runnerLease and renewalWait, but for a test's.
	lease, renewalWait time.Duration

	// dir is the runner's folder.
	dir string

	mu sync.Mutex
	// protocol is RunnerProtocol, but for a test's.
	protocol int
	// run is the sandbox, nil before the start.
	run *sandboxRun
	// browser is the browser it runs in place of one.
	browser *heldPipe
	// holders are the connections on the lease, none since lostAt where it is 0, and lost tells expired once
	// there was none for lease. ending is set once the runner ends whoever comes.
	holders int
	lostAt  time.Time
	lost    *time.Timer
	expired chan struct{}
	ending  bool
	// told is closed once a caller was told that the sandbox ended, and finished once the runner was asked to
	// finish and no task runs in it.
	told, finished chan struct{}
	toldOnce       sync.Once
	finishing      sync.Once
}

func newRunner(log *slog.Logger) *runner {
	return &runner{
		log: log, lease: runnerLease, renewalWait: renewalWait, protocol: RunnerProtocol,
		expired: make(chan struct{}, 1), told: make(chan struct{}), finished: make(chan struct{}),
	}
}

// serve answers the calls on the control socket in dir until the runner's end, which the end of ctx is.
func (r *runner) serve(ctx context.Context, dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !filepath.IsAbs(dir) || !info.IsDir() || info.Mode().Perm()&0o077 != 0 || !ok || int(owner.Uid) != os.Getuid() {
		return fmt.Errorf("the runner's folder %q is not an absolute path of a folder of its account that its account alone opens", dir)
	}
	r.dir = dir
	listener, err := net.Listen("unix", filepath.Join(dir, runnerSocketName))
	if err != nil {
		return fmt.Errorf("the control socket: %w", err)
	}
	server := &http.Server{Handler: r.routes(), ReadHeaderTimeout: 10 * time.Second}
	defer server.Close()
	r.mu.Lock()
	r.lostAt = time.Now()
	r.lost = time.AfterFunc(r.lease, func() {
		select {
		case r.expired <- struct{}{}:
		default:
		}
	})
	r.mu.Unlock()
	go func() { _ = server.Serve(ownAccount{Listener: listener, log: r.log}) }()

	for serving := true; serving; {
		select {
		case <-r.told:
			serving = false
		case <-ctx.Done():
			r.end("the runner is told to end", func() bool { return true })
			serving = false
		case <-r.finished:
			r.end("its Bot's task in hand has ended", func() bool { return true })
			serving = false
		case <-r.expired:
			serving = !r.end("nobody holds the workspace's lease", func() bool {
				return r.holders == 0 && time.Since(r.lostAt) >= r.lease
			})
		}
	}
	// An answer that tells of the end is still being written.
	limit, cancel := context.WithTimeout(context.Background(), runnerAnswers)
	defer cancel()

	return errors.Join(server.Shutdown(limit))
}

// end ends the sandbox, once its engine is not renewing its login, unless still, which it asks with r.mu
// held, says then that the runner goes on. No lease is given from then on. It answers whether it ended.
func (r *runner) end(why string, still func() bool) bool {
	r.mu.Lock()
	run := r.run
	r.mu.Unlock()
	if run != nil {
		ctx, cancel := context.WithTimeout(context.Background(), r.renewalWait)
		_ = run.renewals.wait(ctx, func(*renewal) bool { return true })
		cancel()
	}
	r.mu.Lock()
	r.ending = still()
	ending, run, browser := r.ending, r.run, r.browser
	r.mu.Unlock()
	if ending && browser != nil {
		r.log.Info("the browser ends", "reason", why)
		_ = browser.browser.Close()
	}
	if ending && run != nil {
		r.log.Warn("the workspace ends", "workspace", run.launch.Workspace, "reason", why)
		run.keepTaskEnd()
		run.end(leaseGrace)
	}

	return ending
}

// keepTaskEnd keeps the end of the Bot's last task, which nobody may have read. A task that runs still is
// stopped and has none: it is given to the next sandbox.
func (s *sandboxRun) keepTaskEnd() {
	if s.launch.TaskEnd == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), taskEndWait)
	defer cancel()
	events, err := s.guest.taskEnd(ctx)
	if err == nil && len(events) > 0 {
		err = saveTaskEnd(string(s.launch.TaskEnd), events)
	}
	if err != nil {
		s.log.Warn("the end of the bot's last task is not kept; one that nobody read runs again", "error", err)
	}
}

// ownAccount accepts the connections of this process's own account alone, as the kernel names it.
type ownAccount struct {
	net.Listener
	log *slog.Logger
}

func (l ownAccount) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		uid, err := daemonv1alpha1.PeerUID(conn)
		if err == nil && uid == os.Getuid() {
			return conn, nil
		}
		l.log.Warn("a connection of another account was refused", "uid", uid, "error", err)
		_ = conn.Close()
	}
}

func (r *runner) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+runnerVersionPath, func(w http.ResponseWriter, _ *http.Request) {
		r.mu.Lock()
		version := runnerVersion{Protocol: r.protocol, Unsandboxed: r.run != nil && r.run.launch.Unsandboxed}
		r.mu.Unlock()
		writeJSON(w, version)
	})
	mux.HandleFunc("POST "+runnerLeasePath, r.hold)
	mux.HandleFunc("POST "+runnerStartPath, r.start)
	mux.HandleFunc("GET "+runnerStatePath, func(w http.ResponseWriter, _ *http.Request) {
		r.mu.Lock()
		run, browser := r.run, r.browser
		r.mu.Unlock()
		switch {
		case run != nil:
			writeJSON(w, run.state())
		case browser != nil:
			writeJSON(w, browser.state())
		default:
			writeJSON(w, runnerState{})
		}
	})
	mux.HandleFunc("POST "+runnerBrowserPath, r.startBrowser)
	mux.HandleFunc("POST "+runnerPipePath, r.ofBrowser(func(w http.ResponseWriter, _ *http.Request, browser *heldPipe) {
		if conn := takenOver(w); conn != nil {
			browser.attach(conn)
		}
	}))
	mux.HandleFunc("PUT "+runnerNotePath, r.ofBrowser(func(w http.ResponseWriter, req *http.Request, browser *heldPipe) {
		if err := browser.keep(http.MaxBytesReader(w, req.Body, maxNote)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET "+runnerWaitPath, r.ofRun(func(w http.ResponseWriter, req *http.Request, run *sandboxRun) {
		select {
		case <-run.done:
		case <-req.Context().Done():
			return
		}
		writeJSON(w, run.state())
		r.toldOnce.Do(func() { close(r.told) })
	}))
	mux.HandleFunc("POST "+runnerStopPath, r.ofRun(func(w http.ResponseWriter, req *http.Request, run *sandboxRun) {
		grace, err := time.ParseDuration(req.URL.Query().Get("grace"))
		if err != nil || grace < 0 {
			http.Error(w, "grace is no duration", http.StatusBadRequest)
			return
		}
		go run.end(grace)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST "+runnerKillPath, r.ofRun(func(w http.ResponseWriter, _ *http.Request, run *sandboxRun) {
		run.kill()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST "+runnerFinishPath, func(w http.ResponseWriter, _ *http.Request) {
		r.finishing.Do(func() { go r.finish() })
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("PUT "+runnerEgressPath, r.ofRun(func(w http.ResponseWriter, req *http.Request, run *sandboxRun) {
		var rules runnerEgressRules
		if err := json.NewDecoder(req.Body).Decode(&rules); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if run.egress != nil {
			run.egress.narrow(egressRules{rules: rules.Rules, public: rules.Public})
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	return mux
}

// ofRun answers a call about the sandbox, and 409 before there is one.
func (r *runner) ofRun(call func(http.ResponseWriter, *http.Request, *sandboxRun)) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		run := r.run
		r.mu.Unlock()
		if run == nil {
			http.Error(w, "the runner was given no workspace", http.StatusConflict)
			return
		}
		call(w, req, run)
	}
}

// finishPoll is how often a runner that is to finish asks whether its Bot has a task in hand.
const finishPoll = time.Second

// finish has the runner end once no task runs in its sandbox. Whoever asked for it gives it none.
func (r *runner) finish() {
	defer close(r.finished)
	r.mu.Lock()
	run := r.run
	r.mu.Unlock()
	for run != nil && run.guest.work(context.Background()) == botsession.Working {
		select {
		case <-run.done:
			return
		case <-time.After(finishPoll):
		}
	}
}

func writeJSON(w http.ResponseWriter, answer any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

// hold keeps the runner going until the caller's connection ends. One that ends already is held by nobody.
func (r *runner) hold(w http.ResponseWriter, _ *http.Request) {
	r.mu.Lock()
	ending := r.ending
	if !ending {
		r.holders++
		r.lost.Stop()
	}
	r.mu.Unlock()
	if ending {
		http.Error(w, "the runner ends", http.StatusConflict)
		return
	}
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.holders--; r.holders == 0 {
			r.lostAt = time.Now()
			r.lost.Reset(r.lease)
		}
	}()
	if conn := takenOver(w); conn != nil {
		defer conn.Close()
		_, _ = io.Copy(io.Discard, conn)
	}
}

// takenOver is the connection of a request that was answered, whose caller sends nothing on it before the
// answer. It is nil where it cannot be had.
func takenOver(w http.ResponseWriter) net.Conn {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "the connection cannot be taken over", http.StatusInternalServerError)
		return nil
	}
	if _, err := io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"); err != nil {
		_ = conn.Close()
		return nil
	}

	return conn
}

func (r *runner) start(w http.ResponseWriter, req *http.Request) {
	var launch runnerLaunch
	if err := json.NewDecoder(req.Body).Decode(&launch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.run != nil || r.browser != nil || r.ending {
		http.Error(w, "the runner has a sandbox, or ends", http.StatusConflict)
		return
	}
	run, err := startSandbox(launch, r.dir, r.log.With("workspace", launch.Workspace), r.network)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	r.run = run
	writeJSON(w, run.state())
}

// sandboxRun is the sandbox a runner runs.
type sandboxRun struct {
	launch runnerLaunch
	log    *slog.Logger
	pid    int
	// signals is held while the process is signalled, and dead set before it is waited for: from then on its
	// number may be another's.
	signals  sync.Mutex
	dead     bool
	guest    *guestClient
	egress   *egressProxy
	renewals renewals
	done     chan struct{}
	err      error // why it ended, read after done
	// release undoes what the start took, once the sandbox ended.
	release func()
}

// startSandbox starts the sandbox of launch: the helper's socket, the egress proxy where it sends out, and
// its process, which dies with this one.
func startSandbox(launch runnerLaunch, dir string, log *slog.Logger, network hostnet.Net) (_ *sandboxRun, err error) {
	run := &sandboxRun{launch: launch, log: log, guest: newGuestClient(string(launch.Guest)), done: make(chan struct{})}
	var login *os.File
	var held *groups
	run.release = func() {
		if held != nil {
			held.close()
		}
		if run.egress != nil {
			run.egress.close()
		}
		launch.removeLeftovers()
		if login != nil {
			_ = login.Close()
		}
	}
	defer func() {
		if err != nil {
			run.release()
		}
	}()
	if launch.LoginLock != "" {
		// Its caller holds the lock as this one does, until the sandbox started.
		if login, err = os.OpenFile(string(launch.LoginLock), os.O_RDWR, 0o600); err != nil {
			return nil, fmt.Errorf("the login folder's lock: %w", err)
		}
		if err := unix.Flock(int(login.Fd()), unix.LOCK_SH|unix.LOCK_NB); err != nil { //nolint:gosec // a descriptor fits
			return nil, fmt.Errorf("the login folder's lock: %w", err)
		}
	}
	listener, err := guestListener(string(launch.Guest))
	if err != nil {
		return nil, fmt.Errorf("the helper's socket: %w", err)
	}
	defer listener.Close()
	options, err := sealedOptions(launch.Options)
	if err != nil {
		return nil, fmt.Errorf("the sandbox's options: %w", err)
	}
	defer options.Close()
	if launch.Egress != nil {
		if err := run.startEgress(*launch.Egress, network); err != nil {
			return nil, err
		}
	}
	if launch.Groups != nil {
		// Before anything of the sandbox starts, so that it is in the
		// sandbox's group. A workspace runs without them rather than
		// not at all.
		if held, err = startGroups(*launch.Groups, filepath.Join(dir, moveDirName), string(launch.MemoryStops), log); err != nil {
			log.Warn("commands have no group of their own", "error", err)
		}
	}
	output, err := openLog(string(launch.Log))
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(launch.Argv[0], launch.Argv[1:]...) //nolint:gosec // the provider builds every argument
	cmd.Env = []string{"PATH=" + workspacePath}
	cmd.ExtraFiles = []*os.File{listener, options}
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = sandboxOutputDelay
	// The sandbox dies with the thread that started it, which waits for it, so with the runner.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the sandbox
		if err := withScore(conversationScore, log, cmd.Start); err != nil {
			started <- err
			return
		}
		run.pid = cmd.Process.Pid
		started <- nil
		run.awaitDeath()
		if err := cmd.Wait(); !errors.Is(err, exec.ErrWaitDelay) {
			run.err = err
		}
		_ = output.Close()
		// Of one that was killed, the inner processes end after the one waited for.
		awaitSandbox(string(launch.Guest))
		run.release()
		close(run.done)
	}()
	if err := <-started; err != nil {
		_ = output.Close()
		return nil, fmt.Errorf("start the sandbox: %w", err)
	}

	return run, nil
}

// awaitDeath returns once the sandbox's process ended, before anything waits for it.
func (s *sandboxRun) awaitDeath() {
	for unix.Waitid(unix.P_PID, s.pid, nil, unix.WEXITED|unix.WNOWAIT, nil) == unix.EINTR { //nolint:errorlint // an errno
	}
	s.signals.Lock()
	defer s.signals.Unlock()
	s.dead = true
}

// guestListener is the helper's socket at path, as the sandbox inherits it.
func guestListener(path string) (*os.File, error) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	defer listener.Close()
	listener.SetUnlinkOnClose(false)

	return listener.File()
}

// sealedOptions is a file in memory of the options, as bubblewrap's --args reads them: a NUL ends each, so an
// option that holds one would be more than one.
func sealedOptions(options []string) (*os.File, error) {
	if slices.ContainsFunc(options, func(option string) bool { return strings.ContainsRune(option, 0) }) {
		return nil, errors.New("one of them holds a NUL")
	}
	fd, err := unix.MemfdCreate("options", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), "options") //nolint:gosec // a descriptor fits
	_, err = file.WriteString(strings.Join(options, "\x00") + "\x00")
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}

	return file, nil
}

func (s *sandboxRun) startEgress(e runnerEgress, network hostnet.Net) error {
	dir := string(e.Dir)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	rules := egressRules{rules: e.Rules, public: e.Public, any: e.Any, login: e.Login, pcTold: e.PCTold, turns: string(e.Turns)}
	if e.RenewsAt != "" {
		rules.renewing = renewing{in: &s.renewals, host: e.RenewsAt, workspace: s.launch.Workspace, file: string(e.LoginFile), lock: string(e.RenewsUnder), within: e.RenewsWithin}
	}
	if e.GatewayBot != "" {
		trust, err := newGatewayTrust(dir, string(e.GatewayDir), e.GatewayBot, hostRoots(hostRootFiles))
		if err != nil {
			return err
		}
		rules.gateway = &gatewayRoute{dir: string(e.GatewayDir), bot: e.GatewayBot, trust: trust}
	}
	proxy, err := startEgress(filepath.Join(dir, egressSocketName), rules, s.log, network)
	if err != nil {
		return fmt.Errorf("the egress proxy: %w", err)
	}
	s.egress = proxy

	return nil
}

func (s *sandboxRun) state() runnerState {
	state := runnerState{PID: s.pid, Workspace: s.launch.Workspace, runnerMade: s.launch.runnerMade}
	select {
	case <-s.done:
		state.Ended = true
		if s.err != nil {
			state.Error = s.err.Error()
		}
	default:
		state.Renewing = s.renewals.under(func(*renewal) bool { return true })
	}

	return state
}

// kill ends the sandbox's outer process group; each stage dies with its parent, and the PID namespace with
// its first process, so nothing of the workspace outlives it.
func (s *sandboxRun) kill() {
	s.signals.Lock()
	defer s.signals.Unlock()
	if !s.dead {
		_ = syscall.Kill(-s.pid, syscall.SIGKILL)
	}
}

// end stops the sandbox: the helper's stop, then the kill past grace and the margin.
func (s *sandboxRun) end(grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), stopMargin)
	err := s.guest.stop(ctx, grace)
	cancel()
	if err != nil {
		s.log.Debug("the helper took no stop; ending the sandbox", "error", err)
		s.kill()
	}
	select {
	case <-s.done:
	case <-time.After(grace + stopMargin):
		s.kill()
		<-s.done
	}
}

// maxLog is the size a workspace's log is begun anew at, the one before kept beside it.
const maxLog = 4 << 20

// earlierLog is the end of the name of the log before.
const earlierLog = ".1"

// rotatedLog is a workspace's log, which it writes for the sandbox so that it begins anew while that runs.
type rotatedLog struct {
	path string
	file *os.File
	size int64
	// warned is set once a failure was logged: it is likely to be the next line's too.
	warned bool
}

// openLog opens a workspace's log to append to.
func openLog(path string) (*rotatedLog, error) {
	l := &rotatedLog{path: path}

	return l, l.open()
}

func (l *rotatedLog) open() error {
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // the provider names the path
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	l.file, l.size = file, info.Size()

	return nil
}

// Write takes all of p whatever becomes of the file, since a sandbox whose output is not read stands still.
func (l *rotatedLog) Write(p []byte) (int, error) {
	if l.file == nil || l.full(p) {
		if err := l.renew(p); err != nil && !l.warned {
			l.warned = true
			slog.Warn("a workspace's log could not be begun anew; what does not fit is left out", "path", l.path, "error", err)
		}
	}
	if l.file != nil {
		n, _ := l.file.Write(p)
		l.size += int64(n)
	}

	return len(p), nil
}

// full reports whether p goes in no more. A log that holds nothing takes a p of any size.
func (l *rotatedLog) full(p []byte) bool { return l.size > 0 && l.size+int64(len(p)) > maxLog }

// renew opens the log for p, a new one where p does not go in: the one before is emptied where it cannot be
// kept beside it.
func (l *rotatedLog) renew(p []byte) error {
	var failed error
	if l.file == nil {
		if failed = l.open(); failed != nil || !l.full(p) {
			return failed
		}
	}
	_ = l.Close()
	if failed = os.Rename(l.path, l.path+earlierLog); failed != nil {
		if err := os.Truncate(l.path, 0); err != nil {
			return errors.Join(failed, err)
		}
	}

	return errors.Join(failed, l.open())
}

func (l *rotatedLog) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil

	return err
}

// runnerOf holds the process that listens at the other end of conn, which lives is asked of once it is held:
// another may have its number by then.
func runnerOf(conn net.Conn, lives func() error) (runnerProcess, error) {
	of, ok := conn.(*net.UnixConn)
	if !ok {
		return runnerProcess{}, errors.New("the lease is no Unix socket's")
	}
	raw, err := of.SyscallConn()
	if err != nil {
		return runnerProcess{}, err
	}
	var peer *unix.Ucred
	var asked error
	if err := errors.Join(raw.Control(func(fd uintptr) {
		peer, asked = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) //nolint:gosec // a descriptor fits
	}), asked); err != nil {
		return runnerProcess{}, err
	}
	fd, err := unix.PidfdOpen(int(peer.Pid), unix.PIDFD_NONBLOCK)
	if err != nil {
		return runnerProcess{}, err
	}
	process := os.NewFile(uintptr(fd), "runner") //nolint:gosec // a descriptor fits
	held, err := process.SyscallConn()
	if err := errors.Join(err, lives()); err != nil {
		_ = process.Close()
		return runnerProcess{}, err
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		defer process.Close()
		_ = held.Read(func(fd uintptr) bool {
			ended := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}} //nolint:gosec // a descriptor fits
			n, err := unix.Poll(ended, 0)

			return n > 0 || err != nil && !errors.Is(err, unix.EINTR)
		})
	}()

	send := func(signal unix.Signal) func() {
		return func() {
			_ = held.Control(func(fd uintptr) {
				_ = unix.PidfdSendSignal(int(fd), signal, nil, 0) //nolint:gosec // a descriptor fits
			})
		}
	}

	return runnerProcess{gone: gone, pid: int(peer.Pid), kill: send(unix.SIGKILL), tell: send(unix.SIGTERM)}, nil
}

// spawnRunner starts the program of a runner on dir, as this process's child that dies with it.
func (b bubblewrap) spawnRunner(args []string, dir string) (runnerProcess, error) {
	cmd := exec.Command(b.helper, append(append([]string{}, args...), "--dir", dir)...) //nolint:gosec // the place names the program
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	started, gone := make(chan error, 1), make(chan struct{})
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with the runner
		err := cmd.Start()
		started <- err
		if err == nil {
			_ = cmd.Wait()
		}
		close(gone)
	}()
	if err := <-started; err != nil {
		return runnerProcess{}, fmt.Errorf("start the workspace's runner: %w", err)
	}

	return runnerProcess{gone: gone, pid: cmd.Process.Pid, kill: func() { _ = cmd.Process.Kill() }}, nil
}
