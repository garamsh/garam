package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// The host sandbox is told whose own login an account is by what the daemon's store wrote of it.
func TestHostSandboxConfig_NamesTheBotWhoseOwnLoginAnAccountIs(t *testing.T) {
	var cfg daemonConfig
	cfg.options.StateDir = t.TempDir()
	cfg.loginsDir = filepath.Join(cfg.options.StateDir, "logins")
	store := accounts.Open(nil).WithLogins(daemon.AccountsDir(cfg.options.StateDir), cfg.loginsDir)
	own, err := store.CreatePendingOwn("uid-a")
	require.NoError(t, err)
	of := hostSandboxConfig(cfg, "pc", false).AccountOwner
	require.NotNil(t, of)

	assert.Equal(t, "uid-a", of("claude-code", own))
	assert.Empty(t, of("claude-code", "default"))
}
