package loginrun

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// ClaudeConfig is what the Claude sign-in runner is given.
type ClaudeConfig struct {
	// Program is Claude Code's command, a path or a name looked up on the daemon's PATH at each run;
	// "claude" where empty.
	Program string
	// ShowWithin and AuthoriseWithin override how long a run may take to print its address and how
	// long a person has to finish the login; zero is signInTimeout and v1alpha1.CodeWait. A test sets
	// them.
	ShowWithin, AuthoriseWithin time.Duration
}

// NewClaude returns the daemon.ClaudeSigner that runs Claude Code's own `claude auth login` with
// CLAUDE_CONFIG_DIR set to an account's folder (bot ADR 0077). The run is Claude Code's, as the
// person's terminal would run it: it writes its login into the folder itself, and the daemon opens,
// reads and copies none of it.
func NewClaude(cfg ClaudeConfig) daemon.ClaudeSigner {
	if cfg.Program == "" {
		cfg.Program = "claude"
	}

	return &claudeSigner{cfg: cfg}
}

// statusTimeout bounds Claude Code's own check that the sign-in took.
const statusTimeout = 30 * time.Second

// claudeSignedIn is what `claude auth login` prints once it has a login.
const claudeSignedIn = "Login successful"

type claudeSigner struct{ cfg ClaudeConfig }

// Status asks Claude Code's own `claude auth status` whether dir is signed in. It reports a login it
// holds as signed in without asking the provider.
func (c *claudeSigner) Status(ctx context.Context, dir string) string {
	ctx, cancel := context.WithTimeout(ctx, statusTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.cfg.Program, "auth", "status")
	cmd.Env = runEnv(dir)
	ownGroup(cmd)
	cmd.Cancel = func() error { killRun(cmd); return nil }
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return v1alpha1.LoginLoggedIn
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return v1alpha1.LoginNotInstalled
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return v1alpha1.LoginMissing
	}

	return v1alpha1.LoginUnknown
}

// ownEnv are the prefixes of the variables that make Claude Code use a login of the daemon's own
// environment instead of the folder's, whatever they are called: a sign-in run inherits none of them.
var ownEnv = []string{"CLAUDE_", "ANTHROPIC_"}

// runEnv is the daemon's environment without any variable of Claude Code or the API, and with the
// account's folder.
func runEnv(dir string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !hasAnyPrefix(kv, ownEnv) {
			env = append(env, kv)
		}
	}

	return append(env, "CLAUDE_CONFIG_DIR="+dir)
}

// SignInFolder starts the sign-in in dir and answers the address Claude Code printed.
func (c *claudeSigner) SignInFolder(ctx context.Context, dir string) (daemon.LoginSignIn, error) {
	// A folder that already holds a login is reported signed in however its new sign-in ends.
	held := c.Status(ctx, dir) != v1alpha1.LoginMissing
	cmd := exec.Command(c.cfg.Program, "auth", "login")
	cmd.Env = runEnv(dir)
	ownGroup(cmd)
	r := &claudeRun{program: c.cfg.Program, env: cmd.Env, held: held, authoriseWithin: orDefault(c.cfg.AuthoriseWithin, v1alpha1.CodeWait), seen: make(chan struct{}), done: make(chan struct{})}
	r.lines.onAddress = func() { close(r.seen) }
	r.lines.awaited = claudeSignedIn
	cmd.Stdout, cmd.Stderr = &r.lines, &r.lines
	// A child Claude Code left behind must not hold the run open once the run is killed.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return nil, errors.New("no Claude Code is installed on this PC")
		}
		return nil, fmt.Errorf("start Claude Code's sign-in: %w", err)
	}
	r.cmd = cmd
	go r.wait()
	timeout := time.NewTimer(orDefault(c.cfg.ShowWithin, signInTimeout))
	defer timeout.Stop()
	select {
	case <-r.seen:
		return r, nil
	case <-r.done:
		return nil, errors.New("the sign-in of Claude Code ended before it showed an address")
	case <-timeout.C:
		r.End()
		return nil, errors.New("the sign-in of Claude Code showed no address in time")
	case <-ctx.Done():
		r.End()
		return nil, ctx.Err()
	}
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}

	return false
}

// claudeRun is one running `claude auth login`.
type claudeRun struct {
	program         string
	env             []string
	held            bool
	cmd             *exec.Cmd
	lines           lineSink
	authoriseWithin time.Duration
	seen            chan struct{}
	done            chan struct{}
	err             error
	ended           atomic.Bool
	once            sync.Once
}

func (r *claudeRun) wait() {
	r.err = r.cmd.Wait()
	r.lines.close()
	close(r.done)
}

// URL is the address Claude Code printed.
func (r *claudeRun) URL() string { return r.lines.address() }

// UserCode is empty: the person finishes the login in the browser and types no code.
func (*claudeRun) UserCode() string { return "" }

// Code is not for this sign-in: it ends by itself.
func (*claudeRun) Code(string) error {
	return errors.New("a Claude sign-in takes no code")
}

// End ends the run.
func (r *claudeRun) End() {
	r.ended.Store(true)
	r.once.Do(func() {
		killRun(r.cmd)
		<-r.done
	})
}

// Wait waits for the person to finish the login in their browser: Claude Code ends the run by itself
// once its login is written, which the daemon does not read. A clean end alone is no sign-in: the
// folder must be one Claude Code reports signed in, and where it was so before the run, the run must
// also have said that it signed in.
func (r *claudeRun) Wait(verifying func()) error {
	select {
	case <-r.done:
	case <-time.After(r.authoriseWithin):
		r.End()
		return errors.New("the sign-in was not finished in time")
	}
	if r.ended.Load() || r.err != nil {
		return errors.New("the sign-in of Claude Code did not complete")
	}
	// Claude Code's own answer, not a read of the folder: a login the person abandoned can still end
	// the run cleanly.
	status := exec.Command(r.program, "auth", "status")
	status.Env = r.env
	ownGroup(status)
	timer := time.AfterFunc(statusTimeout, func() { killRun(status) })
	defer timer.Stop()
	if err := status.Run(); err != nil {
		return errors.New("no sign-in in the account's folder is reported by Claude Code")
	}
	if r.held && !r.lines.sawAwaited() {
		return errors.New("Claude Code did not report that the new sign-in finished")
	}

	return nil
}
