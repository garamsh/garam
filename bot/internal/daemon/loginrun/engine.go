package loginrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// engineHome is the folder a run of an engine sees as its HOME, a private folder of the daemon's
// for that run alone (bot ADR 0068).
const engineHome = "/home/login"

// userCodeShape is the one-time code a device sign-in shows: groups of capital letters and digits
// joined by a hyphen, on a line that is no address.
var userCodeShape = regexp.MustCompile(`(?:^|[^A-Za-z0-9-])([A-Z0-9]{4,6}-[A-Z0-9]{4,8})(?:$|[^A-Za-z0-9-])`)

// signInTimeout bounds how long a sign-in run may take to print its address and code. A person has
// the session's own ten minutes (v1alpha1.CodeWait, LOGIN-8) to type the code: the run's wait is that
// one value, so the engine's wait and the session's expiry cannot drift apart.
const signInTimeout = 60 * time.Second

// engineKind is what differs between the engines whose login the daemon runs (bot ADR 0068): the
// engine's commands and how its login is made into the files the store holds.
type engineKind struct {
	// program is the engine's command, found on the daemon's PATH at each run.
	program string
	// signIn is the engine's own device sign-in.
	signIn []string
	// verify is the engine's one authenticated turn.
	verify []string
	// hosts are the names a run of the engine reaches on port 443 alone.
	hosts []string
	// harvest makes the login files of the copy in home from what the engine left there after a
	// sign-in or a call; nil where the engine writes its login files itself.
	harvest func(ctx context.Context, run engineRunner, home, dir string) error
	// install makes the engine read the login files of the copy in home, nil where the engine reads
	// them where they are.
	install func(ctx context.Context, run engineRunner, home, dir string) error
}

var openAIHosts = []string{"openai.com", "*.openai.com", "chatgpt.com", "*.chatgpt.com"}

// engineKinds are the engines whose login the daemon runs. Antigravity is not one: no headless login
// of `agy` is known (bot ADR 0068).
var engineKinds = map[string]engineKind{
	"codex": {
		program: "codex",
		signIn:  []string{"codex", "login", "--device-auth"},
		verify:  []string{"codex", "exec", "--skip-git-repo-check", "--ephemeral", "Reply with the single word OK."},
		hosts:   openAIHosts,
	},
	"opencode": {
		program: "opencode",
		signIn:  []string{"opencode", "auth", "login", "openai", "--method", "chatgpt-headless", "--standalone"},
		verify:  []string{"opencode", "run", "Reply with the single word OK."},
		hosts:   openAIHosts,
		install: func(ctx context.Context, run engineRunner, home, dir string) error {
			_, err := runToEnd(ctx, run, engineRun{
				argv: []string{"opencode", "auth", "import", filepath.Join(engineHome, ".local/share/opencode/auth.json"), "--standalone"},
				home: home,
			})
			return err
		},
		harvest: func(ctx context.Context, run engineRunner, home, dir string) error {
			out, err := runToEnd(ctx, run, engineRun{argv: []string{"opencode", "auth", "export", "--standalone"}, home: home})
			if err != nil {
				return err
			}
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dir, "auth.json"), out, 0o600)
		},
	},
}

// EngineConfig is what a runner of an engine's login is given.
type EngineConfig struct {
	// Harness is the engine's name, as interface 2 names it: codex or opencode.
	Harness string
	// Store is the place's engine login folder, --engine-login-dir.
	Store string
	// Sandbox is the host sandbox the runs are made in.
	Sandbox hostworkspace.SandboxConfig
	// Logger receives what a run reports; slog.Default() where nil.
	Logger *slog.Logger
	// Program is the engine's command, a path or a name looked up on the daemon's PATH at each run;
	// the engine's own name where empty.
	Program string
}

// NewEngine returns the daemon.LoginHarness that signs the place in to an engine on the host, with
// the engine's own device sign-in in a sandbox of its own, and writes the login it makes to the
// engine's folder of the place's store (bot ADR 0068).
func NewEngine(cfg EngineConfig) (daemon.LoginHarness, error) {
	kind, ok := engineKinds[cfg.Harness]
	if !ok {
		return nil, fmt.Errorf("loginrun: %q is not an engine whose login the daemon runs", cfg.Harness)
	}
	if !filepath.IsAbs(cfg.Store) {
		return nil, errors.New("loginrun: the store is an absolute path")
	}
	if err := os.MkdirAll(cfg.Store, 0o700); err != nil {
		return nil, fmt.Errorf("loginrun: the engine login store: %w", err)
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Sandbox.Logger == nil {
		cfg.Sandbox.Logger = cfg.Logger
	}
	if cfg.Program == "" {
		cfg.Program = kind.program
	}
	sandbox, err := hostworkspace.NewSandbox(cfg.Sandbox)
	if err != nil {
		return nil, fmt.Errorf("loginrun: %w", err)
	}

	return &engineHarness{name: cfg.Harness, kind: kind, store: cfg.Store, log: cfg.Logger, renew: hostworkspace.RefreshLogin, run: &sandboxRunner{sandbox: sandbox, program: cfg.Program, hosts: kind.hosts, log: cfg.Logger}}, nil
}

// engineHarness is one engine's login at the place.
type engineHarness struct {
	name  string
	kind  engineKind
	store string
	log   *slog.Logger
	run   engineRunner
	// showWithin and authoriseWithin override how long a run may take to show its address and code
	// and how long a person has to authorise; zero is signInTimeout and v1alpha1.CodeWait. A test sets
	// them.
	showWithin, authoriseWithin time.Duration
	// renew renews the store's login where its access token ends soon; the daemon holds the refresh
	// token (bot ADR 0069).
	renew func(ctx context.Context, harness, storeDir string) (bool, error)
}

func orDefault(d, fallback time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return fallback
}

// Harness is the engine's name.
func (h *engineHarness) Harness() string { return h.name }

// Check reads the store alone, with no network and no use of the account (LOGIN-2).
func (h *engineHarness) Check(context.Context) (daemon.LoginFinding, error) {
	digest, _, err := hostworkspace.ReadLogin(h.name, h.store)
	switch {
	case errors.Is(err, hostworkspace.ErrNoLogin):
		return daemon.LoginFinding{Token: daemon.TokenNone}, nil
	case err != nil:
		return daemon.LoginFinding{Token: daemon.TokenMalformed}, nil
	}

	return daemon.LoginFinding{Token: daemon.TokenPresent, Digest: digest}, nil
}

// Verify makes the engine's one authenticated turn on a private copy of the store's login and
// reports what the provider answered (LOGIN-2). The store's access token is renewed first where it
// ends soon, and the copy holds no refresh token, so nothing the turn does changes the store (bot
// ADR 0069).
func (h *engineHarness) Verify(ctx context.Context) (daemon.LoginFinding, error) {
	finding, err := h.Check(ctx)
	if err != nil || finding.Token != daemon.TokenPresent {
		return finding, err
	}
	if _, err := h.renew(ctx, h.name, h.store); err != nil {
		h.log.Warn("an engine's login was not renewed before its check", "harness", h.name, "error", err)
	}
	home, err := os.MkdirTemp("", "garam-engine-login-")
	if err != nil {
		return daemon.LoginFinding{}, err
	}
	defer os.RemoveAll(home)
	copied, err := hostworkspace.NewLoginCopy(h.name, h.store, home)
	if err != nil {
		return daemon.LoginFinding{}, err
	}
	verdict, reason, err := h.call(ctx, home, copied.Dir())
	if err != nil {
		return daemon.LoginFinding{}, err
	}
	finding.Verdict, finding.Reason = verdict, reason

	return finding, nil
}

// call runs the engine's authenticated turn in home, whose login files are in dir, and reads its
// verdict from the exit code and from what the engine says of the login alone. Nothing it prints is
// kept or logged (LOGIN-7).
func (h *engineHarness) call(ctx context.Context, home, dir string) (daemon.LoginVerdict, string, error) {
	if h.kind.install != nil {
		if err := h.kind.install(ctx, h.run, home, dir); err != nil {
			return daemon.VerdictNone, "", err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	out, code, err := runWithCode(ctx, h.run, engineRun{argv: h.kind.verify, home: home, network: true})
	switch {
	case ctx.Err() != nil:
		return daemon.VerdictInconclusive, "the call ran out of time", nil
	case err != nil:
		return daemon.VerdictNone, "", err
	case code == 0:
		return daemon.VerdictVerified, "", nil
	case refusedLogin.Match(out):
		return daemon.VerdictRefused, "", nil
	}

	return daemon.VerdictInconclusive, fmt.Sprintf("the call exited %d", code), nil
}

// refusedLogin is what an engine prints where the provider refused its login: an HTTP 401, or the
// engine's own wording of a login that is no longer valid.
var refusedLogin = regexp.MustCompile(`(?i)\b401\b|unauthori[sz]ed|invalid_grant|token_expired|refresh token (?:was|has been) (?:already used|revoked|expired)|log ?in again|sign ?in again|not logged in`)

// SignIn starts the engine's own device sign-in and answers the address and the code it shows
// (LOGIN-4, LOGIN-10). The login it makes is verified with the engine's authenticated call and
// written to the store only then.
func (h *engineHarness) SignIn(ctx context.Context) (daemon.LoginSignIn, error) {
	return h.signIn(ctx, nil)
}

// SignInAccount is SignIn for a further account of the engine (ACCT-5): the login the engine makes is
// verified as SignIn's is and handed to keep, and the engine's own login in the store is not changed.
func (h *engineHarness) SignInAccount(ctx context.Context, keep func(dir string) error) (daemon.LoginSignIn, error) {
	return h.signIn(ctx, keep)
}

func (h *engineHarness) signIn(ctx context.Context, keep func(dir string) error) (daemon.LoginSignIn, error) {
	home, err := os.MkdirTemp("", "garam-engine-login-")
	if err != nil {
		return nil, err
	}
	where := hostworkspace.EnginePath[h.name]
	s := &deviceSignIn{h: h, keep: keep, home: home, dir: filepath.Join(home, where.Path), seen: make(chan struct{}), done: make(chan struct{})}
	s.lines.onBoth = func() { close(s.seen) }
	proc, err := h.run.start(engineRun{argv: h.kind.signIn, home: home, network: true, stdout: &s.lines})
	if err != nil {
		_ = os.RemoveAll(home)
		return nil, fmt.Errorf("start the engine's sign-in: %w", err)
	}
	s.proc = proc
	go s.wait()
	timeout := time.NewTimer(orDefault(h.showWithin, signInTimeout))
	defer timeout.Stop()
	select {
	case <-s.seen:
		return s, nil
	case <-s.done:
		s.End()
		return nil, errors.New("the engine's sign-in ended before it showed an address and a code")
	case <-timeout.C:
		s.End()
		return nil, errors.New("the engine's sign-in showed no address and code in time")
	case <-ctx.Done():
		s.End()
		return nil, ctx.Err()
	}
}

// deviceSignIn is one running device sign-in (LOGIN-10).
type deviceSignIn struct {
	h *engineHarness
	// keep takes the verified login of an account's sign-in instead of the store (ACCT-5).
	keep func(dir string) error
	home string
	dir  string
	proc engineProc
	// lines receives the run's output and keeps the first address and the first code of it alone.
	lines lineSink

	seen  chan struct{}
	done  chan struct{}
	exit  int
	werr  error
	once  sync.Once
	began atomic.Bool
}

// wait ends the sign-in when the run ends.
func (s *deviceSignIn) wait() {
	s.exit, s.werr = s.proc.Wait()
	s.lines.close()
	close(s.done)
}

// URL is the address the engine showed (LOGIN-5).
func (s *deviceSignIn) URL() string { return s.lines.address() }

// UserCode is the code the engine showed.
func (s *deviceSignIn) UserCode() string { return s.lines.userCode() }

// Code is not for a device sign-in (LOGIN-10).
func (s *deviceSignIn) Code(string) (string, error) {
	return "", errors.New("a device sign-in takes no code")
}

// End ends the run and removes its folder, answering true: nothing of the store changes before the
// verified login is written, and the write itself is not cancellable once begun (LOGIN-8).
func (s *deviceSignIn) End() bool {
	s.once.Do(func() {
		s.proc.Kill()
		<-s.done
		_ = os.RemoveAll(s.home)
	})
	return !s.began.Load()
}

// Wait waits for the person to authorise, then verifies the login the engine made and writes it to
// the store (LOGIN-4). The engine's login is made at its own folder of the run's home.
func (s *deviceSignIn) Wait(verifying func()) (string, error) {
	select {
	case <-s.done:
	case <-time.After(orDefault(s.h.authoriseWithin, v1alpha1.CodeWait)):
		s.End()
		return "", errors.New("the sign-in was not authorised in time")
	}
	defer func() { s.once.Do(func() { _ = os.RemoveAll(s.home) }) }()
	if s.werr != nil || s.exit != 0 {
		return "", errors.New("the engine's sign-in did not complete")
	}
	verifying()
	ctx := context.Background()
	if s.h.kind.harvest != nil {
		if err := s.h.kind.harvest(ctx, s.h.run, s.home, s.dir); err != nil {
			return "", errors.New("the engine's login could not be read")
		}
	}
	verdict, _, err := s.h.call(ctx, s.home, s.dir)
	if err != nil || verdict != daemon.VerdictVerified {
		return "", errors.New("the provider did not accept the login the engine made")
	}
	s.began.Store(true)
	if s.keep != nil {
		return "", s.keep(s.dir)
	}
	if err := hostworkspace.ImportLoginFrom(s.h.name, s.dir, s.h.store); err != nil {
		return "", errors.New("the login could not be written to the store")
	}
	digest, _, err := hostworkspace.ReadLogin(s.h.name, s.h.store)
	if err != nil {
		return "", errors.New("the login written to the store could not be read")
	}

	return digest, nil
}

// lineSink reads the output of a sign-in run line by line, keeping the first https address and the
// first code of it, and signals once it has both (LOGIN-5, LOGIN-7): nothing else the run prints is
// kept.
type lineSink struct {
	mu      sync.Mutex
	pending []byte
	url     string
	code    string
	closed  bool
	onBoth  func()
	// addressOnly has onBoth called once the address is seen, for a sign-in that shows no code.
	addressOnly bool
}

func (l *lineSink) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending = append(l.pending, p...)
	for {
		i := bytes.IndexAny(l.pending, "\r\n")
		if i < 0 {
			break
		}
		l.line(string(l.pending[:i]))
		l.pending = l.pending[i+1:]
	}
	if len(l.pending) > 1<<16 {
		l.pending = nil
	}

	return len(p), nil
}

func (l *lineSink) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed && len(l.pending) > 0 {
		l.line(string(l.pending))
	}
	l.closed, l.pending = true, nil
}

func (l *lineSink) line(raw string) {
	links, text := terminalText(raw)
	if l.url == "" {
		if address, ok := httpsAddress(links, text); ok {
			l.url = address
		}
	}
	if l.code == "" && !strings.Contains(text, "://") {
		if m := userCodeShape.FindStringSubmatch(text); m != nil {
			l.code = m[1]
		}
	}
	if l.url != "" && (l.code != "" || l.addressOnly) && l.onBoth != nil {
		l.onBoth()
		l.onBoth = nil
	}
}

func (l *lineSink) address() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.url
}

func (l *lineSink) userCode() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.code
}

// engineRun is one run of an engine's command in a home folder of its own.
type engineRun struct {
	argv []string
	// home is a host folder the run sees at engineHome, as its HOME, and may write.
	home    string
	network bool
	stdin   io.Reader
	stdout  io.Writer
}

// engineProc is a running engine command.
type engineProc interface {
	Wait() (int, error)
	Kill()
}

// engineRunner starts engine commands. The daemon injects the host sandbox's; a test injects a
// runner of its own.
type engineRunner interface {
	start(r engineRun) (engineProc, error)
}

// runToEnd runs r and answers its standard output, an error where it does not exit 0.
func runToEnd(ctx context.Context, run engineRunner, r engineRun) ([]byte, error) {
	out, code, err := runWithCode(ctx, run, r)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("%s exited %d", r.argv[0], code)
	}
	return out, nil
}

// runWithCode runs r to its end, or until ctx ends, and answers what it printed and its exit code.
func runWithCode(ctx context.Context, run engineRunner, r engineRun) ([]byte, int, error) {
	var out bytes.Buffer
	var mu sync.Mutex
	r.stdout = writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return out.Write(p)
	})
	proc, err := run.start(r)
	if err != nil {
		return nil, 0, err
	}
	stop := context.AfterFunc(ctx, proc.Kill)
	defer stop()
	code, err := proc.Wait()
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}
	mu.Lock()
	defer mu.Unlock()

	return append([]byte(nil), out.Bytes()...), code, err
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// sandboxRunner runs engine commands in the host sandbox, as the daemon's own account, with the
// engine found again at each run so that an update the owner installs takes effect.
type sandboxRunner struct {
	sandbox *hostworkspace.Sandbox
	program string
	hosts   []string
	log     *slog.Logger
}

func (r *sandboxRunner) start(c engineRun) (engineProc, error) {
	found, err := exec.LookPath(r.program)
	if err != nil {
		return nil, fmt.Errorf("the engine's program: %w", err)
	}
	if found, err = filepath.Abs(found); err != nil {
		return nil, err
	}
	program, err := filepath.EvalSymlinks(found)
	if err != nil {
		return nil, fmt.Errorf("the engine's program: %w", err)
	}
	binds := []hostworkspace.Bind{
		{Source: filepath.Dir(found), Target: filepath.Dir(found)},
		{Source: filepath.Dir(program), Target: filepath.Dir(program)},
		{Source: c.home, Target: engineHome, Writable: true},
	}
	command := hostworkspace.Command{
		Argv: c.argv,
		Env: map[string]string{
			"PATH": filepath.Dir(found) + ":" + runPath,
			"HOME": engineHome,
			// An engine reaches its provider alone: no update check or telemetry.
			"OPENCODE_DISABLE_AUTOUPDATE": "1", "OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_DISABLE_LSP_DOWNLOAD": "1",
			"TERM": "dumb", "NO_COLOR": "1",
		},
		Binds:  binds,
		Stdin:  c.stdin,
		Stdout: c.stdout,
		Stderr: c.stdout,
	}
	if c.network {
		command.Hosts = r.hosts
	}
	proc, err := r.sandbox.Start(command)
	if err != nil {
		return nil, fmt.Errorf("start the engine's run: %w", err)
	}

	return &sandboxProc{proc}, nil
}

type sandboxProc struct{ *hostworkspace.Process }

func (p *sandboxProc) Wait() (int, error) { return p.Process.Wait() }
func (p *sandboxProc) Kill()              { p.Process.Kill() }
