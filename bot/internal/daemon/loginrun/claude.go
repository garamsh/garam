package loginrun

import (
	"context"
	"errors"
	"fmt"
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

type claudeSigner struct{ cfg ClaudeConfig }

// credentialEnv are the variables that make Claude Code use a login of the daemon's own environment
// instead of the folder's, so a sign-in run does not inherit them.
var credentialEnv = []string{"CLAUDE_CONFIG_DIR=", "CLAUDE_CODE_OAUTH_TOKEN=", "ANTHROPIC_API_KEY=", "ANTHROPIC_AUTH_TOKEN="}

// SignInFolder starts the sign-in in dir and answers the address Claude Code printed.
func (c *claudeSigner) SignInFolder(ctx context.Context, dir string) (daemon.LoginSignIn, error) {
	cmd := exec.Command(c.cfg.Program, "auth", "login")
	for _, kv := range os.Environ() {
		if !hasAnyPrefix(kv, credentialEnv) {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "CLAUDE_CONFIG_DIR="+dir)
	r := &claudeRun{authoriseWithin: orDefault(c.cfg.AuthoriseWithin, v1alpha1.CodeWait), seen: make(chan struct{}), done: make(chan struct{})}
	r.lines.addressOnly = true
	r.lines.onBoth = func() { close(r.seen) }
	cmd.Stdout, cmd.Stderr = &r.lines, &r.lines
	// A child Claude Code left behind must not hold the run open once the run is killed.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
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
		return nil, errors.New("Claude Code's sign-in ended before it showed an address")
	case <-timeout.C:
		r.End()
		return nil, errors.New("Claude Code's sign-in showed no address in time")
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
func (*claudeRun) Code(string) (string, error) {
	return "", errors.New("a Claude sign-in takes no code")
}

// End ends the run and answers true: the daemon writes nothing the run could be in the middle of.
func (r *claudeRun) End() bool {
	r.ended.Store(true)
	r.once.Do(func() {
		_ = r.cmd.Process.Kill()
		<-r.done
	})

	return true
}

// Wait waits for the person to finish the login in their browser: Claude Code ends the run by itself
// once its login is written, which the daemon does not read.
func (r *claudeRun) Wait(verifying func()) (string, error) {
	select {
	case <-r.done:
	case <-time.After(r.authoriseWithin):
		r.End()
		return "", errors.New("the sign-in was not finished in time")
	}
	if r.ended.Load() || r.err != nil {
		return "", errors.New("Claude Code's sign-in did not complete")
	}

	return "", nil
}
