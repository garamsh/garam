package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// credentialTrap puts a named pipe where an engine keeps its credential file. A reader that opens a
// named pipe blocks until a writer comes, so a daemon that opened one would either hang or still
// hold it open, and Opened tells which pipe a reader holds.
type credentialTrap struct{ paths []string }

func trapCredentials(t *testing.T, paths ...string) *credentialTrap {
	t.Helper()
	for _, path := range paths {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, syscall.Mkfifo(path, 0o600))
	}
	return &credentialTrap{paths: paths}
}

// Opened answers the trapped files a reader holds open: opening a named pipe to write without
// blocking fails with ENXIO while no reader has it open.
func (c *credentialTrap) Opened(t *testing.T) []string {
	t.Helper()
	var opened []string
	for _, path := range c.paths {
		f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			_ = f.Close()
			opened = append(opened, path)
			continue
		}
		require.True(t, errors.Is(err, syscall.ENXIO), "%s: %v", path, err)
	}
	return opened
}

// within runs step and fails the test where it does not return in time, as a step blocked opening a
// trapped file would not.
func within(t *testing.T, what string, step func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		step()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return: the daemon is blocked opening an engine's credential file", what)
	}
}

// The daemon keeps, copies, renews and reads no subscription login (bot ADR 0097): an engine runs on
// the login folder the person signed in to, and the daemon chooses, rests and expires a Claude
// account from what the engine says alone (ADR 0077). Every account step of a Bot's life is run with
// the engines' credential files at the places they keep them, and none of them is opened.
func TestDaemon_OpensNoEnginesCredentialFile_ADR0097(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", "")
	s, store, _, _, second := accountPlace(t)
	login, err := store.Folder(hostworkspace.ClaudeHarness, accounts.DefaultID)
	require.NoError(t, err)
	further, err := store.Folder(hostworkspace.ClaudeHarness, second)
	require.NoError(t, err)
	trap := trapCredentials(t,
		filepath.Join(login, ".credentials.json"),
		filepath.Join(further, ".credentials.json"),
		filepath.Join(home, ".claude", ".credentials.json"),
		filepath.Join(home, ".claude.json"),
		filepath.Join(home, ".codex", "auth.json"),
		filepath.Join(home, ".local", "share", "opencode", "auth.json"),
	)

	within(t, "the account steps", func() {
		_, err := s.Accounts(hostworkspace.ClaudeHarness)
		require.NoError(t, err)
		_, err = s.EngineAccount("mira")
		require.NoError(t, err)
		failTask(t, s, "mira", "m1", "You've hit your usage limit. Try again in 2 hours.")
		failTask(t, s, "mira", "m2", "OAuth token has expired. Please run /login")
		// Every account is resting or expired now, which the daemon tells without a credential.
		_, err = s.EngineAccount("mira")
		require.ErrorIs(t, err, ErrAuthExhausted)
		require.NoError(t, s.SetAccountLabel(hostworkspace.ClaudeHarness, second, "Work"))
		_ = s.Logins()
	})

	require.Empty(t, trap.Opened(t), "the daemon opened an engine's credential file")
}
