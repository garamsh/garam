package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

const (
	claudeTokenOne = "sk-ant-oat01-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-"
	claudeTokenTwo = "sk-ant-oat01-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-"
	claudeTokenNew = "sk-ant-oat01-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-"
)

// claudeHarness is the Claude login whose code sign-in verifies a token and hands it to keep, as the
// loginrun harness does for a further account (ACCT-5, bot ADR 0073).
type claudeHarness struct {
	token string
}

func (h *claudeHarness) Harness() string { return "claude-code" }
func (h *claudeHarness) Check(context.Context) (LoginFinding, error) {
	return LoginFinding{Token: TokenNone}, nil
}

func (h *claudeHarness) Verify(context.Context) (LoginFinding, error) {
	return LoginFinding{Token: TokenNone}, nil
}

func (h *claudeHarness) SignIn(context.Context) (LoginSignIn, error) {
	return nil, errors.New("not under test")
}

func (h *claudeHarness) SignInAccount(_ context.Context, keep func(string) error) (LoginSignIn, error) {
	return &claudeRun{token: h.token, keep: keep}, nil
}

type claudeRun struct {
	token string
	keep  func(string) error
}

func (r *claudeRun) URL() string { return "https://claude.example/authorize" }
func (r *claudeRun) End() bool   { return true }
func (r *claudeRun) Code(string) (string, error) {
	dir, err := os.MkdirTemp("", "claude-test-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "oauth-token"), []byte(r.token), 0o600); err != nil {
		return "", err
	}

	return "", r.keep(dir)
}

func claudePlace(t *testing.T, token string) (*service, *accounts.Store) {
	t.Helper()
	dir := t.TempDir()
	loginDir := filepath.Join(dir, "login")
	require.NoError(t, os.MkdirAll(loginDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(loginDir, "oauth-token"), []byte(claudeTokenOne), 0o600))
	store := accounts.Open("", nil).WithClaude(loginDir, filepath.Join(dir, "claude-accounts"))
	opts := Options{
		StateDir: filepath.Join(dir, "state"), DeclarationsDir: filepath.Join(dir, "declarations"), BindingsDir: filepath.Join(dir, "bindings"),
		Accounts: store, LoginOwners: []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)
	s := svc.(*service)
	s.logins["claude-code"] = &login{Login: v1alpha1.Login{Harness: "claude-code", State: v1alpha1.LoginUnknown}, harness: &claudeHarness{token: token}}

	return s, store
}

func claudeIDs(t *testing.T, s *service) []string {
	t.Helper()
	list, err := s.Accounts("claude-code")
	require.NoError(t, err)
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}

	return out
}

func TestStartLogin_AFurtherClaudeAccountIsKeptByTokenDigestAndTheDefaultLoginIsLeftAlone(t *testing.T) {
	s, store := claudePlace(t, claudeTokenTwo)
	assert.Equal(t, []string{"default"}, claudeIDs(t, s))
	_, err := s.Accounts("codex")
	assert.ErrorIs(t, err, ErrNotFound, "no engines folder: no engine accounts")

	l, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.NoError(t, err)
	_, err = s.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "code#state")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		got, err := s.Login("claude-code")
		return err == nil && got.Session != nil && got.Session.State == v1alpha1.SessionSucceeded
	}, 5*time.Second, 10*time.Millisecond)

	assert.Len(t, claudeIDs(t, s), 2)
	got, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.NotEqual(t, v1alpha1.LoginLoggedIn, got.State, "the place's own login is not what the session signed in")
	list, err := store.List("claude-code")
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(store.Dir("claude-code"), list[1].ID, "oauth-token"))
}

func TestStartLogin_AClaudeTokenThePlaceHoldsIsRefusedWithoutNamingIt(t *testing.T) {
	s, _ := claudePlace(t, claudeTokenOne)
	l, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount)
	require.NoError(t, err)
	_, err = s.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "code#state")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		got, err := s.Login("claude-code")
		return err == nil && got.Session != nil && got.Session.State == v1alpha1.SessionFailed
	}, 5*time.Second, 10*time.Millisecond)
	got, err := s.Login("claude-code")
	require.NoError(t, err)
	assert.Equal(t, "the place already holds this account", got.Session.Message)
	assert.NotContains(t, got.Session.Message, "sk-ant")
	assert.Len(t, claudeIDs(t, s), 1)
}

func TestStartLogin_AnExpiredFurtherClaudeAccountIsSignedInAgainUnderItsIdWithANewToken(t *testing.T) {
	s, store := claudePlace(t, claudeTokenTwo)
	added, err := store.Add("claude-code", claudeFolderOf(t, claudeTokenTwo), "Work")
	require.NoError(t, err)
	require.NoError(t, store.Expire("claude-code", added.ID))

	// `claude setup-token` prints a new token: another digest, the same account the person named.
	s.logins["claude-code"].harness = &claudeHarness{token: claudeTokenNew}
	l, err := s.StartLogin(context.Background(), "claude-code", added.ID)
	require.NoError(t, err)
	assert.Equal(t, added.ID, l.Session.Account)
	_, err = s.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "code#state")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		got, err := s.Login("claude-code")
		return err == nil && got.Session != nil && got.Session.State == v1alpha1.SessionSucceeded
	}, 5*time.Second, 10*time.Millisecond)

	list, err := store.List("claude-code")
	require.NoError(t, err)
	require.Len(t, list, 2, "the account is replaced, not added")
	assert.Equal(t, added.ID, list[1].ID)
	assert.Equal(t, accounts.StateReady, list[1].State)
	assert.Equal(t, "Work", list[1].Label)
	raw, err := os.ReadFile(filepath.Join(store.Dir("claude-code"), added.ID, "oauth-token"))
	require.NoError(t, err)
	assert.Equal(t, claudeTokenNew, string(raw))
}

func TestStartLogin_AClaudeAccountSignedInAgainWithATokenThePlaceHoldsIsRefused(t *testing.T) {
	s, store := claudePlace(t, claudeTokenOne)
	added, err := store.Add("claude-code", claudeFolderOf(t, claudeTokenTwo), "")
	require.NoError(t, err)
	l, err := s.StartLogin(context.Background(), "claude-code", added.ID)
	require.NoError(t, err)
	_, err = s.AnswerLoginCode(context.Background(), "claude-code", l.Session.ID, "c")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		got, err := s.Login("claude-code")
		return err == nil && got.Session != nil && got.Session.State == v1alpha1.SessionFailed
	}, 5*time.Second, 10*time.Millisecond)
	raw, err := os.ReadFile(filepath.Join(store.Dir("claude-code"), added.ID, "oauth-token"))
	require.NoError(t, err)
	assert.Equal(t, claudeTokenTwo, string(raw), "the account keeps its token")
}

func claudeFolderOf(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "oauth-token"), []byte(token), 0o600))

	return dir
}
