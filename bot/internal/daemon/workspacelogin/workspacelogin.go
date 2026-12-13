// Package workspacelogin signs Claude Code in inside a workspace, the container or the Machine of a
// bot, with Claude Code's own `claude auth login` (bot ADR 0077 decision 5, garamsh/garam#2733). The
// workspace API's Exec answers once, when the command ends, and `claude auth login` waits for the
// person, so the login runs detached in the workspace with its output in a file and its input from a
// FIFO: one short Exec reads the file for the address and one writes the pasted code into the FIFO.
// The credential stays in the workspace's own Claude Code folder; nothing here reads or copies it.
package workspacelogin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// Execer is the part of a workspace provider a sign-in uses.
type Execer interface {
	Exec(ctx context.Context, name workspace.Name, req workspace.ExecRequest) (workspace.ExecResult, error)
}

// Config is what differs between workspaces and tests; its zero value is the workspace's own.
type Config struct {
	// Program is Claude Code's command in the workspace; "claude" where empty.
	Program string
	// Poll is how long Address waits between two reads of the output file; 500ms where zero.
	Poll time.Duration
}

// MaxCode is the longest code a person may paste, in bytes.
const MaxCode = 1024

// execTimeout bounds each short Exec.
const execTimeout = 20 * time.Second

// ErrNoAddress is Address's answer when the login printed none in time.
var ErrNoAddress = errors.New("the sign-in of Claude Code printed no address in time")

// SignIn is one sign-in running in one workspace.
type SignIn struct {
	ex   Execer
	name workspace.Name
	cfg  Config
	// dir is the folder the workspace made for this sign-in alone (mktemp -d, mode 0700): it holds the
	// output file, the FIFO and the process id, and no credential.
	dir string
}

func (c Config) program() string {
	if c.Program == "" {
		return "claude"
	}

	return c.Program
}

func (c Config) poll() time.Duration {
	if c.Poll > 0 {
		return c.Poll
	}

	return 500 * time.Millisecond
}

// startScript makes a private folder with mktemp -d, the output file and the FIFO, starts the login
// detached as the leader of a session of its own, and answers the folder's name. The login's standard
// input is the FIFO opened for reading and writing, so it neither blocks the open nor sees an end of
// input between two writers.
const startScript = `set -e
umask 077
program="$1"
dir=$(mktemp -d)
mkfifo "$dir/in"
: > "$dir/out"
setsid nohup sh -c 'exec "$0" auth login <> "$1/in" > "$1/out" 2>&1' "$program" "$dir" >/dev/null 2>&1 &
echo $! > "$dir/pid"
printf '%s\n' "$dir"
`

// Start begins a sign-in in the workspace, in a folder of its own.
func Start(ctx context.Context, ex Execer, name workspace.Name, cfg Config) (*SignIn, error) {
	s := &SignIn{ex: ex, name: name, cfg: cfg}
	res, err := s.run(ctx, "sh", "-c", startScript, "sh", cfg.program())
	if err != nil {
		return nil, fmt.Errorf("start Claude Code's sign-in in the workspace: %w", err)
	}
	dir := strings.TrimSpace(string(res.Stdout))
	if res.ExitCode != 0 || !path.IsAbs(dir) || strings.ContainsAny(dir, "\r\n") {
		return nil, errors.New("the sign-in of Claude Code could not be started in the workspace")
	}
	s.dir = dir

	return s, nil
}

func (s *SignIn) run(ctx context.Context, argv ...string) (workspace.ExecResult, error) {
	return s.ex.Exec(ctx, s.name, workspace.ExecRequest{Command: argv, Timeout: execTimeout})
}

var (
	ansi       = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	addressRun = regexp.MustCompile(`https://[^\s"'<>]+`)
)

// Address reads the output file until Claude Code has printed its https address, and answers it. The
// output holds no credential: it is what the login says to the person.
func (s *SignIn) Address(ctx context.Context, within time.Duration) (string, error) {
	deadline := time.Now().Add(within)
	for {
		res, err := s.run(ctx, "cat", s.dir+"/out")
		if err != nil {
			return "", fmt.Errorf("read Claude Code's sign-in output: %w", err)
		}
		if m := addressRun.FindString(ansi.ReplaceAllString(string(res.Stdout), "")); m != "" {
			return m, nil
		}
		if time.Now().After(deadline) {
			return "", ErrNoAddress
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(s.cfg.poll()):
		}
	}
}

// writeScript refuses at once, instead of blocking on a FIFO nobody reads, when the login has ended.
const writeScript = `[ -p "$2/in" ] && kill -0 "$(cat "$2/pid")" 2>/dev/null || exit 3
printf '%s\n' "$1" > "$2/in"
`

// SubmitCode writes the code the person pasted, and a newline, into the login's FIFO. The code is one
// line without control characters.
func (s *SignIn) SubmitCode(ctx context.Context, code string) error {
	if code == "" || len(code) > MaxCode || strings.ContainsFunc(code, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return errors.New("a code is one line of 1 to 1024 bytes")
	}
	res, err := s.run(ctx, "sh", "-c", writeScript, "sh", code, s.dir)
	if err != nil {
		return fmt.Errorf("hand the code to Claude Code: %w", err)
	}
	if res.ExitCode != 0 {
		return errors.New("the code could not be handed to Claude Code: its sign-in is not running")
	}

	return nil
}

// SignedIn asks Claude Code itself, with `claude auth status --json`, whether the workspace is signed
// in: its `loggedIn` answer where it gives one, and its exit status where it does not. Which of the
// two Claude Code gives for a signed-out folder is checked at the real sign-in (verify-on-pc).
func (s *SignIn) SignedIn(ctx context.Context) (bool, error) {
	res, err := s.run(ctx, s.cfg.program(), "auth", "status", "--json")
	if err != nil {
		return false, fmt.Errorf("ask Claude Code for its sign-in status: %w", err)
	}
	var status struct {
		LoggedIn *bool `json:"loggedIn"`
	}
	if json.Unmarshal(res.Stdout, &status) == nil && status.LoggedIn != nil {
		return *status.LoggedIn, nil
	}

	return res.ExitCode == 0, nil
}

// Cancel ends the login with its whole process group and removes its folder, which holds the output
// and the FIFO and no credential.
func (s *SignIn) Cancel(ctx context.Context) error {
	if _, err := s.run(ctx, "sh", "-c", stopScript, "sh", s.dir); err != nil {
		return fmt.Errorf("end Claude Code's sign-in in the workspace: %w", err)
	}

	return nil
}

const stopScript = `dir="$1"
pid=$(cat "$dir/pid" 2>/dev/null)
if [ -n "$pid" ]; then kill -- -"$pid" 2>/dev/null || kill "$pid" 2>/dev/null; fi
rm -rf "$dir"
exit 0
`
