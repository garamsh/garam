package hostworkspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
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

// SetDown has the stand-in answer nothing, as a provider that is not reached.
func (p EnginePlace) SetDown(down bool) {
	p.own.mu.Lock()
	defer p.own.mu.Unlock()
	p.own.down = down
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
	if p.harness != ClaudeHarness {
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
