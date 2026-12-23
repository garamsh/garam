package accounts_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon/accounts"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func ids(t *testing.T, s *accounts.Store, harness string) []string {
	t.Helper()
	list, err := s.List(harness)
	require.NoError(t, err)
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

// aPlaceOfBefore is a folder of whole Claude Code folders: two the daemon made, in an order the person
// chose with the PC's own among them, one the person made by hand, and one whose sign-in never ended.
func aPlaceOfBefore(t *testing.T) (dir, first, second string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "claude-accounts")
	first, second = "0a1b2c3d4e5f", "5f4e3d2c1b0a"
	for name, known := range map[string]string{
		first: `{"label":"Work","state":"expired","made":true}`, second: `{"label":"Home","state":"ready","made":true}`,
		"112233445566": `{"state":"ready","made":true,"pending":true}`, "abc": "",
	} {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, name), 0o700))
		if known != "" {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name+".json"), []byte(known), 0o600))
		}
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "order"), []byte(`["`+second+`","default","`+first+`"]`), 0o600))
	return dir, first, second
}

const claude = hostworkspace.ClaudeHarness

func TestAdopt_TakesOverEachAccountWithItsLabelStateAndOrder(t *testing.T) {
	dir, a, b := aPlaceOfBefore(t)
	state := t.TempDir()
	s := accounts.Open(nil).WithLogins(filepath.Join(state, "accounts"), filepath.Join(state, "logins"))
	require.NoError(t, s.Adopt(dir))

	list, err := s.List(claude)
	require.NoError(t, err)
	require.Len(t, list, 4)
	assert.Equal(t, []string{b, "default", a, "abc"}, ids(t, s, claude))
	assert.Equal(t, "Home", list[0].Label)
	assert.Equal(t, accounts.StateExpired, list[2].State)
	assert.Equal(t, "Account abc", list[3].Label)
	unmoved, err := s.Unmoved()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{a: a, b: b, "abc": "abc"}, unmoved)

	// What the place learned since is not undone by the next start, whose folder is there again.
	require.NoError(t, s.Moved(b))
	require.NoError(t, s.Rename(claude, b, "House"))
	require.NoError(t, s.SetOrder(claude, []string{"default", a, b, "abc"}))
	require.NoError(t, os.RemoveAll(filepath.Join(dir, a)))
	require.NoError(t, s.Moved(a))
	require.NoError(t, s.Adopt(dir))
	assert.Equal(t, []string{"default", a, b, "abc"}, ids(t, s, claude))
	list, err = s.List(claude)
	require.NoError(t, err)
	assert.Equal(t, "House", list[2].Label)
	unmoved, err = s.Unmoved()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{b: b, "abc": "abc"}, unmoved)
}

func TestAdopt_AFolderWithNoAccountsNameGivesAnAccountOfItsOwnId(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(t.TempDir(), "claude-accounts")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "My_acct"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "order"), []byte(`["My_acct","default"]`), 0o600))
	s := accounts.Open(nil).WithLogins(filepath.Join(state, "accounts"), filepath.Join(state, "logins"))
	require.NoError(t, s.Adopt(dir))
	list, err := s.List(claude)
	require.NoError(t, err)
	require.Len(t, list, 2)
	id := list[0].ID
	assert.True(t, hostworkspace.ValidAccount(id), id)
	assert.Equal(t, "My_acct", list[0].Label)
	unmoved, err := s.Unmoved()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{id: "My_acct"}, unmoved)
	choice, err := s.Choose(claude, []string{"My_acct"}, false, "")
	require.NoError(t, err)
	assert.Equal(t, id, choice.ID, "a Bot's list goes on naming it as before")
	require.NoError(t, s.Adopt(dir))
	assert.Equal(t, []string{id, "default"}, ids(t, s, claude), "it is taken over once")
}

func TestDropRemoved_TakesALoginThatCameBackToARemovedAccountOutOfUse(t *testing.T) {
	dir, a, b := aPlaceOfBefore(t)
	state := t.TempDir()
	logins := filepath.Join(state, "logins", claude)
	s := accounts.Open(nil).WithLogins(filepath.Join(state, "accounts"), filepath.Dir(logins))
	require.NoError(t, s.Adopt(dir))
	for _, id := range []string{a, "abc"} {
		require.NoError(t, s.Remove(claude, id))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(logins, "abc.kept", "login"), 0o700))
	for _, id := range []string{a, b, "abc"} {
		require.NoError(t, os.MkdirAll(filepath.Join(logins, id, "login"), 0o700))
		require.NoError(t, s.DropRemoved(id))
	}
	assert.NoDirExists(t, filepath.Join(logins, a))
	assert.NoDirExists(t, filepath.Join(logins, "abc"))
	assert.DirExists(t, filepath.Join(logins, b), "an account that is kept has its login")
	kept, err := filepath.Glob(filepath.Join(logins, "abc.kept*"))
	require.NoError(t, err)
	assert.Len(t, kept, 2, "a login the person made is not deleted")
}

func TestAdopt_AnAccountThePersonRemovedIsNotTakenOverAgain(t *testing.T) {
	dir, a, b := aPlaceOfBefore(t)
	state := t.TempDir()
	logins := filepath.Join(state, "logins")
	s := accounts.Open(nil).WithLogins(filepath.Join(state, "accounts"), logins)
	require.NoError(t, s.Adopt(dir))
	for _, id := range []string{a, "abc"} {
		require.NoError(t, os.MkdirAll(filepath.Join(logins, claude, id, "login"), 0o700))
		require.NoError(t, s.Remove(claude, id))
		require.NoDirExists(t, filepath.Join(logins, claude, id))
		require.ErrorIs(t, s.Remove(claude, id), accounts.ErrNotFound)
	}
	require.DirExists(t, filepath.Join(logins, claude, "abc.kept"), "the login of a folder the person made is theirs")
	require.DirExists(t, filepath.Join(dir, a), "the folder of before stays")
	require.NoError(t, s.Adopt(dir))
	assert.Equal(t, []string{b, "default"}, ids(t, s, claude))
}

func TestStore_KeepsTheAccountsOfLoginFoldersByWhatItKnowsOfThem(t *testing.T) {
	state := t.TempDir()
	logins := filepath.Join(state, "logins")
	s := accounts.Open(nil).WithLogins(filepath.Join(state, "accounts"), logins)
	// What a login folder's neighbours are called names no account.
	for _, name := range []string{"claude-code/0a1b.signin-1", "claude-code/zz", "moving"} {
		require.NoError(t, os.MkdirAll(filepath.Join(logins, name), 0o700))
	}
	assert.True(t, s.Keeps("codex"))
	assert.False(t, s.Keeps("opencode"))
	assert.False(t, s.Keeps("antigravity"))
	assert.Equal(t, []string{"default"}, ids(t, s, claude))
	assert.Equal(t, []string{"default"}, ids(t, s, "codex"))

	a, err := s.Create("Work")
	require.NoError(t, err)
	assert.Equal(t, []string{"default", a.ID}, ids(t, s, claude))
	require.NoDirExists(t, filepath.Join(logins, claude, a.ID), "its sign-in makes the folder")

	require.NoError(t, s.Expire(claude, "default"))
	choice, err := s.Choose("codex", nil, false, "")
	require.NoError(t, err)
	assert.Equal(t, "default", choice.ID, "another engine's account of the same name")
	choice, err = s.Choose(claude, nil, false, "")
	require.NoError(t, err)
	assert.Empty(t, choice.ID, "a refused login moves no Bot")
	require.NoError(t, s.Use(claude, a.ID, nil))
	choice, err = s.Choose(claude, nil, false, "")
	require.NoError(t, err)
	assert.Equal(t, a.ID, choice.ID)
	require.NoError(t, s.Remove(claude, a.ID))
	assert.Equal(t, []string{"default"}, ids(t, s, claude))
}
