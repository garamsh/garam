package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// noClaudeSignInPlace is accountPlace's service: a place that has no guard, so it keeps no login.
func noClaudeSignInPlace(t *testing.T) *service {
	t.Helper()
	s, _, _, _, _ := accountPlace(t)

	return s
}

// loginFoldersPlace is a place that keeps the accounts of login folders, with no guard yet.
func loginFoldersPlace(t *testing.T) *service {
	t.Helper()
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	opts := Options{
		StateDir:        state,
		DeclarationsDir: filepath.Join(dir, "declarations"),
		BindingsDir:     filepath.Join(dir, "bindings"),
		Accounts:        accounts.Open(nil).WithLogins(AccountsDir(state), filepath.Join(state, "logins")),
		LoginOwners:     []int{1000},
	}
	require.NoError(t, os.MkdirAll(opts.DeclarationsDir, 0o700))
	require.NoError(t, os.MkdirAll(opts.BindingsDir, 0o700))
	svc, err := NewService(opts)
	require.NoError(t, err)

	return svc.(*service)
}

func TestStartLogin_APlaceWithoutClaudeAccountsRunsNoClaudeSignIn(t *testing.T) {
	s := noClaudeSignInPlace(t)
	_, err := s.StartLogin(context.Background(), "claude-code", v1alpha1.NewAccount, "")
	require.ErrorIs(t, err, ErrInvalidRequest)
}

func TestGatewayHostsOf_OnlyASubscriptionClaudeBotsMachineGetsTheFourHosts(t *testing.T) {
	served := workspace.Capabilities{GatewayHosts: true}
	sub := AccessBot{Harness: "claude-code", AuthKind: v1alpha1.AuthKindSubscription}
	assert.Equal(t, []string{"api.anthropic.com:443", "claude.ai:443", "console.anthropic.com:443", "platform.claude.com:443"}, gatewayHostsOf(sub, served))
	assert.Nil(t, gatewayHostsOf(AccessBot{Harness: "claude-code", AuthKind: v1alpha1.AuthKindAPIKey}, served), "an API-key bot goes through the LLM gateway")
	assert.Nil(t, gatewayHostsOf(sub, workspace.Capabilities{}), "a provider with no destination list takes none")
	assert.Nil(t, gatewayHostsOf(AccessBot{Harness: "codex", AuthKind: v1alpha1.AuthKindSubscription}, served), "another harness's bot reaches nothing of Anthropic's")
	got := gatewayHostsOf(sub, served)
	got[0] = "changed"
	assert.Equal(t, "api.anthropic.com:443", ClaudeSubscriptionHosts[0], "the list is a copy")
}

func TestAccessBot_AClaudeBotIsSubscriptionWhereThePlaceKeepsClaudeAccountsAndAPIKeyWhereItDoesNot(t *testing.T) {
	const bot = `{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"kai"},"spec":{"persona":{"role":"Game Lead"},"agent":{"harness":"claude-code"}}}`
	for name, withAccounts := range map[string]bool{"subscription": true, "apiKey": false} {
		var s *service
		if withAccounts {
			s, _ = guardedPlace(t, &loginEngine{})
		} else {
			s = noClaudeSignInPlace(t)
		}
		_, _, err := s.PutObject(v1alpha1.KindBot, "kai", []byte(bot), Precondition{})
		require.NoError(t, err)
		s.SetHost(v1alpha1.HostRunning, "instance-1", "")
		got, ok, err := s.AccessBot("kai")
		require.NoError(t, err)
		require.True(t, ok, name)
		want := v1alpha1.AuthKindAPIKey
		if withAccounts {
			want = v1alpha1.AuthKindSubscription
		}
		assert.Equal(t, want, got.AuthKind, name)
	}
}
