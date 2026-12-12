package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/internal/daemon/accounts"
)

// codexLogin is a Codex login folder of the person sub.
func codexLogin(t *testing.T, sub string) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	id := enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(`{"iss":"https://auth.example","sub":"`+sub+`"}`)) + "." + enc([]byte("sig"))
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"),
		[]byte(`{"tokens":{"id_token":"`+id+`","refresh_token":"secret-`+sub+`"}}`), 0o600))
	return dir
}

func TestEngineLoginImport_AsAccountAddsALoginBesideTheFirstAndPrintsNoSecret(t *testing.T) {
	engines := t.TempDir()
	run := func(args ...string) string {
		cmd := newEngineLoginCommand()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(args)
		require.NoError(t, cmd.Execute())
		return out.String()
	}
	run("import", "codex", "--dir", engines, "--from", codexLogin(t, "owner"))
	out := run("import", "codex", "--dir", engines, "--from", codexLogin(t, "second"), "--as-account", "--label", "Work")

	assert.Contains(t, out, "Work")
	assert.NotContains(t, out, "secret-second")
	list, err := accounts.Open(engines, nil).List("codex")
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, accounts.DefaultID, list[0].ID)
	assert.Equal(t, "Work", list[1].Label)

	// The same login again is the account's own, signed in again: it is ready and keeps its label.
	require.NoError(t, accounts.Open(engines, nil).Expire("codex", list[1].ID))
	out = run("import", "codex", "--dir", engines, "--from", codexLogin(t, "second"), "--as-account")
	assert.Contains(t, out, "is ready")
	list, err = accounts.Open(engines, nil).List("codex")
	require.NoError(t, err)
	assert.Equal(t, accounts.StateReady, list[1].State)
	assert.Equal(t, "Work", list[1].Label)
}

// seeding is a workspace provider that seeds a running workspace from an account.
type seeding struct{ workspace.Provider }

func (seeding) SwitchAccount(context.Context, string, string) (int, error) { return 0, nil }

func TestSwitchersOf_TakesEachLinkedProviderThatSeedsAccountsAndSkipsTheRest(t *testing.T) {
	assert.Empty(t, switchersOf(nil))
	plain := workspaceProviderStub{}
	linked := []daemon.WorkspaceProvider{
		{Name: "host-sandbox", Provider: seeding{}, Isolated: seeding{}},
		{Name: "container", Provider: plain},
	}
	assert.Len(t, switchersOf(linked), 2, "the provider and the one with no network beside it, and not the container provider")
}

// workspaceProviderStub is a workspace provider that cannot seed.
type workspaceProviderStub struct{ workspace.Provider }
