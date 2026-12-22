package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// freshPC is a place as the daemon makes it on a PC: the person's Claude Code folder is there and
// empty, the one account, and a Bot "mira" runs on it.
func freshPC(t *testing.T) (*service, *claudeSignerStub, string) {
	t.Helper()
	dir := t.TempDir()
	login := filepath.Join(dir, ".claude")
	require.NoError(t, os.MkdirAll(login, 0o700))
	stub := &claudeSignerStub{}
	opts := Options{
		StateDir:        filepath.Join(dir, "state"),
		DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:     filepath.Join(dir, "bindings"),
		Accounts:        accounts.Open(nil).WithClaude(login, filepath.Join(dir, "claude-accounts")),
		ClaudeSigner:    stub,
		LoginOwners:     []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)
	s := svc.(*service)
	_, _, err = s.PutObject(v1alpha1.KindBot, "mira", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot",`+
		`"metadata":{"name":"mira"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`), Precondition{})
	require.NoError(t, err)
	s.SetHost(v1alpha1.HostRunning, "instance-1", "")

	return s, stub, login
}

func stateOfClaude(t *testing.T, s *service) (login, account string) {
	t.Helper()
	l, err := s.Login("claude-code")
	require.NoError(t, err)
	list, err := s.Accounts("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 1)

	return l.State, list[0].State
}

func signTerminalIn(t *testing.T, folder string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(folder, ".credentials.json"), []byte("{}"), 0o600))
}

func TestClaudeLogin_SaysWhetherClaudeCodeIsThereAndSignedIn(t *testing.T) {
	s, stub, folder := freshPC(t)

	stub.notInstalled = true
	login, _ := stateOfClaude(t, s)
	assert.Equal(t, v1alpha1.LoginNotInstalled, login)

	stub.notInstalled = false
	login, account := stateOfClaude(t, s)
	assert.Equal(t, v1alpha1.LoginMissing, login, "an empty folder the daemon made is no login")
	assert.Equal(t, v1alpha1.AccountMissing, account, "and no account to call ready")

	signTerminalIn(t, folder)
	login, account = stateOfClaude(t, s)
	assert.Equal(t, v1alpha1.LoginLoggedIn, login)
	assert.Equal(t, string(accounts.StateReady), account)
}

// refuseLogin has a task of mira fail because its provider refused the login.
func refuseLogin(t *testing.T, s *service, folder string) {
	t.Helper()
	signTerminalIn(t, folder)
	_, err := s.EngineAccount("mira")
	require.NoError(t, err)
	failTask(t, s, "mira", "m1", "API Error: 401 OAuth token has expired")
	login, account := stateOfClaude(t, s)
	require.Equal(t, v1alpha1.LoginExpired, login)
	require.Equal(t, string(accounts.StateExpired), account)
}

func TestStartLogin_ASignInMakesARefusedAccountReady(t *testing.T) {
	s, stub, folder := freshPC(t)
	refuseLogin(t, s, folder)

	_, err := s.StartLogin(context.Background(), "claude-code", "")
	require.NoError(t, err)
	claudeSession(t, s, v1alpha1.SessionWaitingForCode)
	close(stub.run.authorised)
	claudeSession(t, s, v1alpha1.SessionSucceeded)

	login, account := stateOfClaude(t, s)
	assert.Equal(t, v1alpha1.LoginLoggedIn, login)
	assert.Equal(t, string(accounts.StateReady), account)
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, got.ID)
}

func TestEngineAccount_ARefusedAccountIsTriedAgainAndReadyOnceATaskRunsOnIt(t *testing.T) {
	s, _, folder := freshPC(t)
	refuseLogin(t, s, folder)

	// The person signs in with claude in a terminal, which tells the daemon nothing.
	got, err := s.EngineAccount("mira")
	require.NoError(t, err)
	assert.Equal(t, accounts.DefaultID, got.ID)
	startTask(t, s, "mira", "m2")
	require.NoError(t, s.ReportTask("instance-1", "mira", "t-m2", hosting.Task{
		Summary: "review", Outcome: v1alpha1.OutcomeDone, Message: "m2",
	}))

	login, account := stateOfClaude(t, s)
	assert.Equal(t, v1alpha1.LoginLoggedIn, login)
	assert.Equal(t, string(accounts.StateReady), account)
}

func TestEngineAccount_ARefusedAccountClaudeCodeReportsSignedOutIsNotTried(t *testing.T) {
	s, _, folder := freshPC(t)
	refuseLogin(t, s, folder)
	require.NoError(t, os.Remove(filepath.Join(folder, ".credentials.json")))

	_, err := s.EngineAccount("mira")
	assert.ErrorIs(t, err, ErrAuthExhausted)
}
