package accounts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var t0 = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

// aPlace makes a store of Claude accounts whose default is the PC's folder, with a clock the test
// moves.
func aPlace(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := t0
	root := t.TempDir()
	login := filepath.Join(root, "pc-claude")
	require.NoError(t, os.Mkdir(login, 0o700))
	s := Open(func() time.Time { return now }).WithClaude(login, filepath.Join(root, "claude-accounts"))
	return s, &now
}

func ids(list []Account) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func TestSetOrder_NamesEveryAccountOnceAndChoiceFollowsIt(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Create("")
	require.NoError(t, err)

	require.Error(t, s.SetOrder("claude-code", []string{a.ID}))
	require.Error(t, s.SetOrder("claude-code", []string{a.ID, a.ID}))
	require.Error(t, s.SetOrder("claude-code", []string{a.ID, "nope"}))
	c, err := s.Choose("claude-code", nil, false)
	require.NoError(t, err)
	assert.Equal(t, DefaultID, c.ID)

	require.NoError(t, s.SetOrder("claude-code", []string{a.ID, DefaultID}))
	list, _ := s.List("claude-code")
	assert.Equal(t, []string{a.ID, DefaultID}, ids(list))
	c, _ = s.Choose("claude-code", nil, false)
	assert.Equal(t, a.ID, c.ID)
}

func TestChoose_SkipsARestingAccountUntilItsResetAndAnExpiredOneAlways(t *testing.T) {
	s, now := aPlace(t)
	a, _ := s.Create("")
	require.NoError(t, s.Rest("claude-code", DefaultID, t0.Add(2*time.Hour)))

	c, err := s.Choose("claude-code", nil, false)
	require.NoError(t, err)
	assert.Equal(t, a.ID, c.ID, "the next account takes over")

	require.NoError(t, s.Rest("claude-code", a.ID, t0.Add(time.Hour)))
	c, _ = s.Choose("claude-code", nil, false)
	assert.Empty(t, c.ID)
	require.NotNil(t, c.ResumesAt)
	assert.Equal(t, t0.Add(time.Hour), *c.ResumesAt, "the first reset is when it resumes")

	*now = t0.Add(time.Hour + time.Second)
	c, _ = s.Choose("claude-code", nil, false)
	assert.Equal(t, a.ID, c.ID, "a reset account is ready again")

	require.NoError(t, s.Expire("claude-code", a.ID))
	c, _ = s.Choose("claude-code", nil, false)
	assert.Empty(t, c.ID)
	assert.Equal(t, t0.Add(2*time.Hour), *c.ResumesAt, "an expired account is never waited for")
}

func TestChoose_UsesABotsOwnListAndSkipsWhatItDoesNotName(t *testing.T) {
	s, _ := aPlace(t)
	a, _ := s.Create("")
	c, _ := s.Choose("claude-code", []string{a.ID}, false)
	assert.Equal(t, a.ID, c.ID)
	c, _ = s.Choose("claude-code", []string{"gone", a.ID, DefaultID}, false)
	assert.Equal(t, a.ID, c.ID, "an account that does not exist is skipped")
	require.NoError(t, s.Rest("claude-code", a.ID, t0.Add(time.Hour)))
	c, _ = s.Choose("claude-code", []string{a.ID}, false)
	assert.Empty(t, c.ID, "the default is not the Bot's to use")
}

func TestRemove_DeletesTheLoginAndTheDefaultStays(t *testing.T) {
	s, _ := aPlace(t)
	a, _ := s.Create("")
	require.NoError(t, s.SetOrder("claude-code", []string{a.ID, DefaultID}))
	assert.ErrorIs(t, s.Remove("claude-code", DefaultID), ErrDefault)
	assert.ErrorIs(t, s.Remove("claude-code", "../x"), ErrNotFound)
	require.NoError(t, s.Remove("claude-code", a.ID))
	assert.NoDirExists(t, filepath.Join(s.Dir("claude-code"), a.ID))
	list, _ := s.List("claude-code")
	assert.Equal(t, []string{DefaultID}, ids(list))
	assert.ErrorIs(t, s.Remove("claude-code", a.ID), ErrNotFound)
}

func TestList_CarriesNoSecret(t *testing.T) {
	s, _ := aPlace(t)
	_, err := s.Create("Work")
	require.NoError(t, err)
	list, _ := s.List("claude-code")
	assert.NotContains(t, strings.ToLower(strings.Join(func() []string {
		var out []string
		for _, a := range list {
			out = append(out, a.ID, a.Label)
		}
		return out
	}(), " ")), "secret")
}

func TestRest_RefusesAResetThatIsNotInTheFuture(t *testing.T) {
	s, _ := aPlace(t)
	assert.ErrorIs(t, s.Rest("claude-code", DefaultID, t0), ErrInvalid)
	assert.ErrorIs(t, s.Rest("claude-code", "nope", t0.Add(time.Hour)), ErrNotFound)
}

// aClaudePlace makes a store that keeps Claude accounts, the PC's folder holding the default.
func aClaudePlace(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	login := filepath.Join(root, "pc-claude")
	require.NoError(t, os.Mkdir(login, 0o700))

	return Open(func() time.Time { return t0 }).WithClaude(login, filepath.Join(root, "claude-accounts")), login
}

func TestClaudeStore_KeepsFoldersAsAccountsAndThePCsFolderAsTheDefault(t *testing.T) {
	s, _ := aClaudePlace(t)
	list, err := s.List("claude-code")
	require.NoError(t, err)
	require.Equal(t, []string{DefaultID}, ids(list))

	a, err := s.Create("Work")
	require.NoError(t, err)
	b, err := s.Create("")
	require.NoError(t, err)
	assert.Regexp(t, `^[0-9a-f]{12}$`, a.ID, "a random id with no dot")
	assert.Equal(t, "Work", a.Label)
	assert.Equal(t, "Account "+b.ID[:4], b.Label)
	info, err := os.Stat(filepath.Join(s.claudeDir, a.ID))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	entries, err := os.ReadDir(filepath.Join(s.claudeDir, a.ID))
	require.NoError(t, err)
	assert.Empty(t, entries, "the store writes nothing in the folder the person signs in to")

	require.NoError(t, s.SetOrder("claude-code", []string{b.ID, DefaultID, a.ID}))
	list, err = s.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{b.ID, DefaultID, a.ID}, ids(list), "the order is kept")

	require.NoError(t, s.Rest("claude-code", b.ID, t0.Add(time.Hour)))
	c, err := s.Choose("claude-code", nil, false)
	require.NoError(t, err)
	assert.Equal(t, DefaultID, c.ID, "an account at its limit is passed over for the next in the order")
	require.NoError(t, s.Expire("claude-code", DefaultID))
	c, err = s.Choose("claude-code", nil, false)
	require.NoError(t, err)
	assert.Equal(t, a.ID, c.ID)
	require.NoError(t, s.Rename("claude-code", a.ID, "Home"))

	require.NoError(t, s.Remove("claude-code", a.ID))
	assert.NoDirExists(t, filepath.Join(s.claudeDir, a.ID))
	assert.ErrorIs(t, s.Remove("claude-code", DefaultID), ErrDefault)
}

func TestClaudeStore_AccountsFolderAloneKeepsAccountsWithNoDefault(t *testing.T) {
	s := Open(nil).WithClaude("", filepath.Join(t.TempDir(), "accounts"))
	assert.True(t, s.Keeps("claude-code"))
	list, err := s.List("claude-code")
	require.NoError(t, err)
	assert.Empty(t, list)
	a, err := s.Create("")
	require.NoError(t, err)
	list, err = s.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{a.ID}, ids(list))

	assert.False(t, Open(nil).Keeps("claude-code"), "no Claude folder, no Claude accounts")
	_, err = Open(nil).Create("")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.False(t, Open(nil).Keeps("codex"), "another engine has the PC's one login and no accounts (bot ADR 0099)")
}

func TestClaudeStore_ReadsNoFileOfTheAccountFolder(t *testing.T) {
	s, login := aClaudePlace(t)
	a, err := s.Create("")
	require.NoError(t, err)
	for _, dir := range []string{login, filepath.Join(s.claudeDir, a.ID)} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte("{"), 0o000))
	}

	list, err := s.List("claude-code")
	require.NoError(t, err)
	assert.Len(t, list, 2, "an unreadable credential file changes nothing, because none is opened")
}

func TestRemove_ClaudeDeletesAFolderItMadeAndSetsAsideOneThePersonMade(t *testing.T) {
	s, _ := aClaudePlace(t)
	made, err := s.Create("Made")
	require.NoError(t, err)
	theirs := filepath.Join(s.claudeDir, "aabbccddeeff")
	require.NoError(t, os.Mkdir(theirs, 0o700))
	secret := filepath.Join(theirs, "state")
	require.NoError(t, os.WriteFile(secret, []byte("the person's sign-in"), 0o600))

	require.NoError(t, s.Remove("claude-code", made.ID))
	assert.NoDirExists(t, filepath.Join(s.claudeDir, made.ID))
	require.NoError(t, s.Remove("claude-code", "aabbccddeeff"))
	list, err := s.List("claude-code")
	require.NoError(t, err)
	assert.NotContains(t, ids(list), "aabbccddeeff", "the account is gone from the place")
	assert.FileExists(t, filepath.Join(theirs+".kept", "state"), "the person's folder is kept, not deleted")
}

// TestNoDaemonPackageNamesACredentialFile fails if the code of the daemon, the providers or the
// Claude adapter names a file Claude Code keeps a login in, so none can open one (bot ADR 0077). It
// is a name check, so it cannot see a path built at run time: TestClaudeStore_ReadsNoFileOfTheAccountFolder is its
// behavioural twin, which runs the store over a folder that cannot be read. The host sandbox's
// profiles name the file, to keep it when they clear its folder and to see that it changed (bot ADR
// 0109), and that package's TestLogins_OpensNoLoginFile is their twin.
func TestNoDaemonPackageNamesACredentialFile(t *testing.T) {
	roots := []string{"../../../internal/daemon", "../../../internal/claudeadapter", "../../../pkg/hostworkspace", "../../../pkg/containerworkspace", "../../../cmd/garam-bot"}
	banned := []string{"oauth-token", ".credentials.json", "CLAUDE_CODE_OAUTH_TOKEN", ".claude.json"}
	checked := 0
	for _, root := range roots {
		require.NoError(t, filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			for _, name := range banned {
				if name == ".credentials.json" && filepath.Base(path) == "profile.go" && filepath.Base(root) == "hostworkspace" {
					continue
				}
				assert.NotContains(t, string(raw), name, path)
			}

			return nil
		}))
	}
	assert.Positive(t, checked)
}
