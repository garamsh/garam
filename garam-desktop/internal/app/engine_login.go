package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoEngineLogin is an account that holds no login of the engine: it
// has not signed in with the engine's own command, or the engine is
// not installed.
var ErrNoEngineLogin = errors.New("this account holds no login of the engine")

// maxEngineLogin is the most bytes of a login the daemon's import
// takes, as garam-bot reads a login file.
const maxEngineLogin = 1 << 20

// EngineLogins reads this account's own login of an engine, the
// auth.json its own command made, which the daemon's import takes.
type EngineLogins interface {
	// Read answers the login of harness, or ErrNoEngineLogin.
	Read(ctx context.Context, harness string) ([]byte, error)
}

// HomeEngineLogins reads an engine's login as this account, where the
// engine's own command keeps it (garam-bot's hostworkspace.EnginePath):
// Codex's auth.json in $CODEX_HOME, ~/.codex by default, and what
// `opencode auth export` prints, the one way out of opencode's
// database (garam-bot ADR 0068).
type HomeEngineLogins struct{}

// Read implements EngineLogins.
func (HomeEngineLogins) Read(ctx context.Context, harness string) ([]byte, error) {
	switch harness {
	case "codex":
		dir := os.Getenv("CODEX_HOME")
		if dir == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			dir = filepath.Join(home, ".codex")
		}
		return readLoginFile(filepath.Join(dir, "auth.json"))
	case "opencode":
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, "opencode", "auth", "export")
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		switch {
		case errors.Is(err, exec.ErrNotFound):
			return nil, ErrNoEngineLogin
		case err != nil:
			// What opencode says of its own failure holds no credential.
			return nil, fmt.Errorf("opencode auth export: %w: %s", err, strings.TrimSpace(stderr.String()))
		}
		if trimmed := bytes.TrimSpace(out); len(trimmed) == 0 || bytes.Equal(trimmed, []byte("[]")) {
			return nil, ErrNoEngineLogin
		}
		return out, nil
	}
	return nil, fmt.Errorf("the daemon imports no login of %q", harness)
}

// readLoginFile reads a login file of at most maxEngineLogin bytes,
// answering ErrNoEngineLogin where there is none.
func readLoginFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoEngineLogin
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxEngineLogin+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxEngineLogin {
		return nil, fmt.Errorf("%s is too large to be a login", path)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, ErrNoEngineLogin
	}
	return raw, nil
}

// importsLogin is each engine whose login the daemon's import takes,
// the engines of garam-bot's hostworkspace.EnginePath.
var importsLogin = map[string]bool{"codex": true, "opencode": true}

// EngineLoginOutcome says what asking for the daemon to take this
// account's login of an engine came to.
type EngineLoginOutcome string

// The outcomes of an engine login's import.
const (
	EngineLoginImported EngineLoginOutcome = "imported"
	// EngineLoginNone is an account that holds no login of the engine,
	// so nothing was asked.
	EngineLoginNone EngineLoginOutcome = "noLogin"
	// EngineLoginNoPkexec is a PC without pkexec, so nothing was asked.
	EngineLoginNoPkexec EngineLoginOutcome = "noPkexec"
	// EngineLoginRefused is a password not given or not accepted.
	EngineLoginRefused EngineLoginOutcome = "refused"
	// EngineLoginFailed is an import that was allowed and did not work,
	// or a login that could not be read.
	EngineLoginFailed EngineLoginOutcome = "failed"
)

// DaemonEngineLogin is the answer of an engine login's import.
type DaemonEngineLogin struct {
	Outcome EngineLoginOutcome `json:"outcome"`
	// Detail is what the programs said, where Outcome is failed. It
	// holds no login: garam-bot prints none.
	Detail string `json:"detail"`
}

// ImportEngineLogin gives the PC's daemon this account's own login of
// harness, codex or opencode, which the person signed in to with the
// engine's own command. The app reads the login as this account and
// hands it to `garam-bot engine-login import` on its standard input,
// through pkexec, which asks for the person's password once; the
// daemon's folder is its account's, which the app cannot write
// (garam-bot ADR 0089, ADR-0306). Neither the login nor any part of it
// is logged or answered.
func (s *DaemonService) ImportEngineLogin(ctx context.Context, harness string) DaemonEngineLogin {
	if !importsLogin[harness] {
		return DaemonEngineLogin{Outcome: EngineLoginFailed, Detail: fmt.Sprintf("the daemon imports no login of %q", harness)}
	}
	login, err := s.logins.Read(ctx, harness)
	switch {
	case errors.Is(err, ErrNoEngineLogin):
		return DaemonEngineLogin{Outcome: EngineLoginNone}
	case err != nil:
		return DaemonEngineLogin{Outcome: EngineLoginFailed, Detail: err.Error()}
	}
	output, err := s.runner.RunInput(ctx, login, "pkexec", daemonCommand, "engine-login", "import", harness)
	clear(login)
	result, detail := classify(output, err)
	switch result {
	case askRan:
		return DaemonEngineLogin{Outcome: EngineLoginImported}
	case askNoPkexec:
		return DaemonEngineLogin{Outcome: EngineLoginNoPkexec}
	case askRefused:
		return DaemonEngineLogin{Outcome: EngineLoginRefused}
	default:
		return DaemonEngineLogin{Outcome: EngineLoginFailed, Detail: detail}
	}
}
