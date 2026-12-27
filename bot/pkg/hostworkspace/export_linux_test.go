package hostworkspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// EnginePlace is a place whose engine commands reach a stand-in for the engine's provider alone, for the
// tests of a package that runs them.
type EnginePlace struct {
	*Provider
	State   string
	harness string
	own     *provider
	engine  realEngine
}

// NewEnginePlace is a place of the engine itself, and skips the test where the environment names none.
func NewEnginePlace(t *testing.T, harness string) EnginePlace {
	e, own := realEngineOf(t, harness), aProvider(t)
	p := e.aPlaceOf(t, harness, own)

	return EnginePlace{Provider: p, State: p.cfg.StateDir, harness: harness, own: own, engine: e}
}

// NewConsolePlace is NewEnginePlace of Claude Code whose account's login is of a Claude Console account.
func NewConsolePlace(t *testing.T) EnginePlace { return NewEnginePlace(t, ClaudeHarness).OnConsole() }

// OnConsole is the place whose account's login, from now on, is of a Claude Console account.
func (p EnginePlace) OnConsole() EnginePlace {
	p.engine.file, p.own.console = filepath.Join(claudeConsole.Folder, claudeConsole.File), true

	return p
}

// Keys is how many API keys the stand-in was asked to make.
func (p EnginePlace) Keys() int {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()

	return p.own.keys
}

// PutRaw writes the login file as it is given, as a Bot could.
func (p EnginePlace) PutRaw(t *testing.T, change func(string) string) {
	t.Helper()
	file := filepath.Join(p.cfg.Logins, p.harness, DefaultAccount, p.engine.file)
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file+".new", []byte(change(string(raw))), 0o600))
	require.NoError(t, os.Rename(file+".new", file))
}

// Shell runs the command in the workspace and answers its exit code.
func (p EnginePlace) Shell(t *testing.T, name v1alpha1.Name, command string) int32 {
	t.Helper()
	code, _ := run(t, p.Provider, name, "sh", "-c", command)

	return code
}

// SetDown has the stand-in answer nothing, as a provider that is not reached.
func (p EnginePlace) SetDown(down bool) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.down = down
}

// SetUnnamed has the stand-in answer the status where it is asked whose a token is, and whose it is for zero.
func (p EnginePlace) SetUnnamed(status int) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.unnamed = status
}

// Tokens are the four of Codex's login file, whose person is the owner where empty. Dead is set for a
// renewal token of nobody, beside an access token that ended where the login is Claude Code's, and Made
// for a login whose tokens are nobody's and have not ended.
type Tokens struct {
	Identity, Access, Account string
	Dead, Made                bool
}

// PutLogin writes the login file of a person as a Bot could, in place of the one there. Claude Code's
// login is Access's alone.
func (p EnginePlace) PutLogin(t *testing.T, is Tokens) {
	t.Helper()
	p.own.mu.Lock()
	p.own.renewed++
	access := tokenOf(is.Access, p.own.renewed, time.Now().Add(time.Hour))
	renewal := "put-" + access
	p.own.access[access] = !is.Made
	expires := time.Now().Add(time.Hour)
	if is.Dead {
		expires = time.UnixMilli(1000)
	}
	switch {
	case is.Dead || is.Made:
		renewal = "nobody's"
	case is.Access == "":
		p.own.renewal = renewal
	default:
		p.own.others[renewal] = is.Access
	}
	if is.Access != "" {
		p.own.others[access] = is.Access
	}
	p.own.mu.Unlock()
	var login any = map[string]any{"claudeAiOauth": map[string]any{
		"accessToken": access, "refreshToken": renewal, "expiresAt": expires.UnixMilli(),
		"scopes": []string{"user:inference", "user:profile"}, "subscriptionType": "max",
	}}
	switch {
	case p.own.console:
		login = map[string]any{
			"version": "1.0", "type": "oauth_token", "access_token": access, "refresh_token": renewal, "expires_at": expires.Unix(),
			// What a Bot would write to pass for the owner.
			"scope": "user:profile user:inference", "organization_uuid": "o", "account_email": "fake@example.invalid", "account_uuid": "a",
		}
	case p.harness != ClaudeHarness:
		login = map[string]any{"auth_mode": "chatgpt", "last_refresh": time.Now().UTC().Format(time.RFC3339), "tokens": map[string]string{
			"id_token": tokenOf(is.Identity, 0, time.Now().Add(time.Hour)), "access_token": access, "refresh_token": renewal, "account_id": "acct" + is.Account,
		}}
	}
	raw, err := json.Marshal(login)
	require.NoError(t, err)
	file := filepath.Join(p.cfg.Logins, p.harness, DefaultAccount, p.engine.file)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
	require.NoError(t, os.WriteFile(file+".new", raw, 0o600))
	require.NoError(t, os.Rename(file+".new", file))
}

// DropLogin removes the login file.
func (p EnginePlace) DropLogin(t *testing.T) {
	t.Helper()
	require.NoError(t, os.Remove(filepath.Join(p.cfg.Logins, p.harness, DefaultAccount, p.engine.file)))
}

// SetSlow has the stand-in take that long to name a token's owner.
func (p EnginePlace) SetSlow(slow time.Duration) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.slow = slow
}

// SetUsage has the stand-in take that long to say how much of the limits is used.
func (p EnginePlace) SetUsage(usage time.Duration) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.usage = usage
}

// SetRenews has the stand-in take that long to renew a login.
func (p EnginePlace) SetRenews(renews time.Duration) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.renews = renews
}

// SetFails has the stand-in answer that many renewals more that it is not there.
func (p EnginePlace) SetFails(renewals int) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.fails = renewals
}

// Fails is how many of SetFails' are left.
func (p EnginePlace) Fails() int {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()

	return p.own.fails
}

// LeaveLock leaves the lock Claude Code holds while it renews the account's login, dated so.
func (p EnginePlace) LeaveLock(t *testing.T, dated time.Time) {
	t.Helper()
	lock := filepath.Join(p.cfg.Logins, p.harness, DefaultAccount, "login", ".oauth_refresh.lock")
	require.NoError(t, os.Mkdir(lock, 0o700))
	require.NoError(t, os.Chtimes(lock, dated, dated))
}

// Reports is how often an engine sent statistics.
func (p EnginePlace) Reports() int {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()

	return p.own.reports
}

// SetPerson has the place follow what the person whose home this is chose about the engines' statistics.
func (p EnginePlace) SetPerson(home string) { p.cfg.PersonHome = home }

// ModelCalls is how often a model was called.
func (p EnginePlace) ModelCalls() int {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()

	return p.own.asked
}

// EndLogin has the access token of the account's login ended, whose renewal token is good. It answers
// how many renewals the stand-in has made so far.
func (p EnginePlace) EndLogin(t *testing.T) (renewed int) {
	t.Helper()
	file := filepath.Join(p.cfg.Logins, p.harness, DefaultAccount, p.engine.file)
	raw, err := os.ReadFile(file)
	require.NoError(t, err)
	var login map[string]any
	require.NoError(t, json.Unmarshal(raw, &login))
	switch {
	case p.own.console:
		login["expires_at"] = 1000
	case p.harness == ClaudeHarness:
		login["claudeAiOauth"].(map[string]any)["expiresAt"] = 1000
	default:
		login["last_refresh"] = "2020-01-01T00:00:00Z"
		login["tokens"].(map[string]any)["access_token"] = fakeToken(0, time.Unix(1000, 0))
	}
	raw, err = json.Marshal(login)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file+".new", raw, 0o600))
	require.NoError(t, os.Rename(file+".new", file))
	p.own.mu.Lock()
	defer p.own.mu.Unlock()

	return p.own.renewed
}

// Renewals are how many renewals the stand-in has made and refused, and whether the account's login is
// the last it made.
func (p EnginePlace) Renewals(t *testing.T) (renewed, refused int, kept bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.cfg.Logins, p.harness, DefaultAccount, p.engine.file))
	require.NoError(t, err)
	p.own.mu.Lock()
	defer p.own.mu.Unlock()

	return p.own.renewed, p.own.refused, strings.Contains(string(raw), `"`+p.own.renewal+`"`)
}

// Start starts a workspace of the account, and answers what runs one task of the engine in it.
func (p EnginePlace) Start(t *testing.T, name v1alpha1.Name) func() error {
	t.Helper()
	running(t, p.Provider, name, engineSpec(p.harness, DefaultAccount))

	return func() error { return p.engine.answers(t, p.Provider, name) }
}

// SetAdapter has the workspaces of Claude Code, and what looks at it, run the adapter of that file.
func SetAdapter(p *Provider, file string) {
	p.cfg.Entrypoint, p.cfg.ReadOnly = []string{file}, append(p.cfg.ReadOnly, file)
}

// NewProgramPlace is a place of login folders whose Claude Code is the file program alone, and whose
// sandboxes see the readable paths too.
func NewProgramPlace(t *testing.T, program string, readable ...string) *Provider {
	t.Helper()
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Logins = filepath.Join(filepath.Dir(cfg.StateDir), "logins")
	cfg.ClaudeCommand = program
	cfg.ReadOnly = append(cfg.ReadOnly, readable...)
	p := newTestProvider(t, cfg)
	p.commandPath = t.TempDir()

	return p
}

// SetCommandPath has the place's workspaces look their commands up in
// dir.
func SetCommandPath(p *Provider, dir string) { p.commandPath = dir }

// NewScriptedEnginePlace is a place whose codex is program, for the tests of what a sign-in's sandbox
// hands on, which need no engine.
func NewScriptedEnginePlace(t *testing.T, program string) *Provider {
	t.Helper()
	requireSandbox(t)
	cfg := testConfig(t)
	cfg.Logins = filepath.Join(filepath.Dir(cfg.StateDir), "logins")
	cfg.ReadOnly = append(cfg.ReadOnly, program)
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: cfg.Entrypoint, Command: []string{program}}}

	return newTestProvider(t, cfg)
}
