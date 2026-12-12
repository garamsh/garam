package accounts

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

var t0 = time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

// folder makes a Codex login folder for the account sub and answers it.
func folder(t *testing.T, sub string) string {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	id := enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(`{"iss":"https://auth.example","sub":"`+sub+`"}`)) + "." + enc([]byte("sig"))
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"), []byte(`{"tokens":{"id_token":"`+id+`","refresh_token":"secret-`+sub+`"}}`), 0o600))
	return dir
}

// aPlace makes a store whose default account is the account "owner", with a clock the test moves.
func aPlace(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := t0
	s := Open(t.TempDir(), func() time.Time { return now })
	require.NoError(t, hostworkspace.ImportLogin("codex", folder(t, "owner"), s.engines))
	return s, &now
}

func ids(list []Account) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func TestAdd_RegistersAnAccountBesideTheDefaultAndKeepsItsSecretInAFileOfTheDaemon(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Add("codex", folder(t, "second"), "Work")
	require.NoError(t, err)
	assert.Equal(t, "Work", a.Label)
	assert.Equal(t, KindSubscription, a.Kind)
	assert.Equal(t, StateReady, a.State)

	list, err := s.List("codex")
	require.NoError(t, err)
	assert.Equal(t, []string{DefaultID, a.ID}, ids(list))

	file := filepath.Join(s.Dir("codex"), a.ID, "auth.json")
	info, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dir, err := os.Stat(filepath.Join(s.Dir("codex"), a.ID))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dir.Mode().Perm())
}

func TestAdd_RefusesTheSameAccountAgainAndAFolderThatIsNoLogin(t *testing.T) {
	s, _ := aPlace(t)
	_, err := s.Add("codex", folder(t, "owner"), "")
	assert.ErrorIs(t, err, ErrDuplicate, "the default account is the owner's")
	_, err = s.Add("codex", folder(t, "second"), "")
	require.NoError(t, err)
	_, err = s.Add("codex", folder(t, "second"), "")
	assert.ErrorIs(t, err, ErrDuplicate)
	_, err = s.Add("codex", t.TempDir(), "")
	assert.ErrorIs(t, err, ErrInvalid)
	_, err = s.Add("codex", folder(t, "third"), strings.Repeat("l", 65))
	assert.ErrorIs(t, err, ErrInvalid)
	_, err = s.Add("agy", folder(t, "third"), "")
	assert.ErrorIs(t, err, ErrNotFound)
}

func TestReplace_MakesAnExpiredAccountReadyWithTheNewLogin(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Add("codex", folder(t, "second"), "Work")
	require.NoError(t, err)
	require.NoError(t, s.Expire("codex", a.ID))

	again, err := s.Replace("codex", folder(t, "second"))
	require.NoError(t, err)
	assert.Equal(t, StateReady, again.State)
	assert.Equal(t, "Work", again.Label, "the label stays")
}

func TestReplaceAccount_DoesNotBringBackAnAccountRemovedMeanwhile(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Add("codex", folder(t, "second"), "Work")
	require.NoError(t, err)
	require.NoError(t, s.Remove("codex", a.ID))

	_, err = s.ReplaceAccount("codex", a.ID, folder(t, "second"))
	assert.ErrorIs(t, err, ErrNotFound)
	assert.NoDirExists(t, filepath.Join(s.Dir("codex"), a.ID))
	list, _ := s.List("codex")
	assert.Equal(t, []string{DefaultID}, ids(list))
}

func TestSetOrder_NamesEveryAccountOnceAndChoiceFollowsIt(t *testing.T) {
	s, _ := aPlace(t)
	a, err := s.Add("codex", folder(t, "second"), "")
	require.NoError(t, err)

	require.Error(t, s.SetOrder("codex", []string{a.ID}))
	require.Error(t, s.SetOrder("codex", []string{a.ID, a.ID}))
	require.Error(t, s.SetOrder("codex", []string{a.ID, "nope"}))
	c, err := s.Choose("codex", nil, false)
	require.NoError(t, err)
	assert.Equal(t, DefaultID, c.ID)

	require.NoError(t, s.SetOrder("codex", []string{a.ID, DefaultID}))
	list, _ := s.List("codex")
	assert.Equal(t, []string{a.ID, DefaultID}, ids(list))
	c, _ = s.Choose("codex", nil, false)
	assert.Equal(t, a.ID, c.ID)
}

func TestChoose_SkipsARestingAccountUntilItsResetAndAnExpiredOneAlways(t *testing.T) {
	s, now := aPlace(t)
	a, _ := s.Add("codex", folder(t, "second"), "")
	require.NoError(t, s.Rest("codex", DefaultID, t0.Add(2*time.Hour)))

	c, err := s.Choose("codex", nil, false)
	require.NoError(t, err)
	assert.Equal(t, a.ID, c.ID, "the next account takes over")

	require.NoError(t, s.Rest("codex", a.ID, t0.Add(time.Hour)))
	c, _ = s.Choose("codex", nil, false)
	assert.Empty(t, c.ID)
	require.NotNil(t, c.ResumesAt)
	assert.Equal(t, t0.Add(time.Hour), *c.ResumesAt, "the first reset is when it resumes")

	*now = t0.Add(time.Hour + time.Second)
	c, _ = s.Choose("codex", nil, false)
	assert.Equal(t, a.ID, c.ID, "a reset account is ready again")

	require.NoError(t, s.Expire("codex", a.ID))
	c, _ = s.Choose("codex", nil, false)
	assert.Empty(t, c.ID)
	assert.Equal(t, t0.Add(2*time.Hour), *c.ResumesAt, "an expired account is never waited for")
}

func TestChoose_UsesABotsOwnListAndSkipsWhatItDoesNotName(t *testing.T) {
	s, _ := aPlace(t)
	a, _ := s.Add("codex", folder(t, "second"), "")
	c, _ := s.Choose("codex", []string{a.ID}, false)
	assert.Equal(t, a.ID, c.ID)
	c, _ = s.Choose("codex", []string{"gone", a.ID, DefaultID}, false)
	assert.Equal(t, a.ID, c.ID, "an account that does not exist is skipped")
	require.NoError(t, s.Rest("codex", a.ID, t0.Add(time.Hour)))
	c, _ = s.Choose("codex", []string{a.ID}, false)
	assert.Empty(t, c.ID, "the default is not the Bot's to use")
}

func TestChoose_UsesAPaidKeyOnlyWhereAllowed(t *testing.T) {
	s := Open(t.TempDir(), func() time.Time { return t0 })
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"), []byte(`[{"id":"c","integrationID":"openai","value":{"type":"key","methodID":"key","key":"sk-secret"}}]`), 0o600))
	require.NoError(t, hostworkspace.ImportLogin("opencode", dir, s.engines))

	list, err := s.List("opencode")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, KindAPIKey, list[0].Kind)
	c, _ := s.Choose("opencode", nil, false)
	assert.Empty(t, c.ID, "a paid key is off by default")
	c, _ = s.Choose("opencode", nil, true)
	assert.Equal(t, DefaultID, c.ID)
}

func TestRemove_DeletesTheLoginAndTheDefaultStays(t *testing.T) {
	s, _ := aPlace(t)
	a, _ := s.Add("codex", folder(t, "second"), "")
	require.NoError(t, s.SetOrder("codex", []string{a.ID, DefaultID}))
	assert.ErrorIs(t, s.Remove("codex", DefaultID), ErrDefault)
	assert.ErrorIs(t, s.Remove("codex", "../x"), ErrNotFound)
	require.NoError(t, s.Remove("codex", a.ID))
	assert.NoDirExists(t, filepath.Join(s.Dir("codex"), a.ID))
	list, _ := s.List("codex")
	assert.Equal(t, []string{DefaultID}, ids(list))
	assert.ErrorIs(t, s.Remove("codex", a.ID), ErrNotFound)
}

func TestList_CarriesNoSecret(t *testing.T) {
	s, _ := aPlace(t)
	_, err := s.Add("codex", folder(t, "second"), "Work")
	require.NoError(t, err)
	list, _ := s.List("codex")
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
	assert.ErrorIs(t, s.Rest("codex", DefaultID, t0), ErrInvalid)
	assert.ErrorIs(t, s.Rest("codex", "nope", t0.Add(time.Hour)), ErrNotFound)
}

const (
	claudeA = "sk-ant-oat01-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-Aa1_-"
	claudeB = "sk-ant-oat01-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-Bb2_-"
	claudeC = "sk-ant-oat01-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-Cc3_-"
	claudeD = "sk-ant-oat01-Dd4_-Dd4_-Dd4_-Dd4_-Dd4_-Dd4_-Dd4_-Dd4_-"
)

func claudeFolder(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "oauth-token"), []byte(token), 0o600))
	return dir
}

// aClaudePlace makes a store that keeps Claude accounts only, the login folder holding the default.
func aClaudePlace(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	login := claudeFolder(t, claudeA)
	return Open("", nil).WithClaude(login, filepath.Join(root, "claude-accounts")), login
}

func TestClaudeStore_KeepsTokensAsAccountsByDigestAndTheLoginFolderAsTheDefault(t *testing.T) {
	s, _ := aClaudePlace(t)
	list, err := s.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{DefaultID}, ids(list))

	a, err := s.Add("claude-code", claudeFolder(t, claudeB), "Work")
	require.NoError(t, err)
	assert.Equal(t, KindSubscription, a.Kind)
	assert.Len(t, a.ID, 12)
	assert.NotContains(t, a.ID, "sk-ant")

	_, err = s.Add("claude-code", claudeFolder(t, claudeB), "again")
	assert.ErrorIs(t, err, ErrDuplicate, "one token is one account")
	_, err = s.Add("claude-code", claudeFolder(t, claudeA), "default again")
	assert.ErrorIs(t, err, ErrDuplicate, "the login folder's token is the default")
	_, err = s.Add("claude-code", claudeFolder(t, "nope"), "")
	assert.ErrorIs(t, err, ErrInvalid)

	list, err = s.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{DefaultID, a.ID}, ids(list))
	assert.Equal(t, filepath.Join(s.claudeDir, a.ID), filepath.Join(s.Dir("claude-code"), a.ID), "the provider's folder of accounts is the store's")
	assert.FileExists(t, filepath.Join(s.claudeDir, a.ID, "oauth-token"))

	require.NoError(t, s.Rest("claude-code", a.ID, t0.Add(time.Hour)))
	c, err := s.Choose("claude-code", nil, false)
	require.NoError(t, err)
	assert.Equal(t, DefaultID, c.ID)
	require.NoError(t, s.Expire("claude-code", DefaultID))
	c, err = s.Choose("claude-code", nil, false)
	require.NoError(t, err)
	assert.Empty(t, c.ID, "the default expired and the other rests")
	require.NotNil(t, c.ResumesAt)

	require.NoError(t, s.Remove("claude-code", a.ID))
	assert.NoDirExists(t, filepath.Join(s.claudeDir, a.ID))
	assert.ErrorIs(t, s.Remove("claude-code", DefaultID), ErrDefault)
}

func TestClaudeStore_ReplaceAccountPutsANewTokenUnderTheNamedIdAndRefusesOnesThePlaceHolds(t *testing.T) {
	s, _ := aClaudePlace(t)
	a, err := s.Add("claude-code", claudeFolder(t, claudeB), "Work")
	require.NoError(t, err)
	other, err := s.Add("claude-code", claudeFolder(t, claudeC), "Other")
	require.NoError(t, err)
	require.NoError(t, s.SetOrder("claude-code", []string{DefaultID, a.ID, other.ID}))
	require.NoError(t, s.Expire("claude-code", a.ID))

	_, err = s.ReplaceAccount("claude-code", a.ID, claudeFolder(t, claudeA))
	assert.ErrorIs(t, err, ErrDuplicate, "the default's token is not a second account")
	_, err = s.ReplaceAccount("claude-code", a.ID, claudeFolder(t, claudeC))
	assert.ErrorIs(t, err, ErrDuplicate, "another account's token is not a second account")
	_, err = s.ReplaceAccount("claude-code", DefaultID, claudeFolder(t, claudeD))
	assert.ErrorIs(t, err, ErrInvalid, "the default is signed in with its own sign-in")
	_, err = s.ReplaceAccount("claude-code", "nobody", claudeFolder(t, claudeD))
	assert.ErrorIs(t, err, ErrNotFound)

	got, err := s.ReplaceAccount("claude-code", a.ID, claudeFolder(t, claudeD))
	require.NoError(t, err)
	assert.Equal(t, a.ID, got.ID, "the id the person named stays")
	assert.Equal(t, StateReady, got.State)
	assert.Equal(t, "Work", got.Label)
	list, err := s.List("claude-code")
	require.NoError(t, err)
	assert.Equal(t, []string{DefaultID, a.ID, other.ID}, ids(list), "the order is kept")
	raw, err := os.ReadFile(filepath.Join(s.Dir("claude-code"), a.ID, "oauth-token"))
	require.NoError(t, err)
	assert.Equal(t, claudeD, string(raw))

	assert.False(t, s.Keeps("codex"), "no engines folder, no engine accounts")
	_, err = s.List("codex")
	assert.ErrorIs(t, err, ErrNotFound)
	assert.False(t, Open(t.TempDir(), nil).Keeps("claude-code"), "no Claude folders, no Claude accounts")
	assert.True(t, Open(t.TempDir(), nil).Keeps("codex"))
}
