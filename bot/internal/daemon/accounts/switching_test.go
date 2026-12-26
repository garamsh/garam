package accounts

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const claude = "claude-code"

// threeAccounts is a place with two accounts beside the default one.
func threeAccounts(t *testing.T) (s *Store, now *time.Time, b, c string) {
	t.Helper()
	s, now = aPlace(t)
	second, err := s.Create("")
	require.NoError(t, err)
	third, err := s.Create("")
	require.NoError(t, err)

	require.NoError(t, s.SetOrder(claude, []string{DefaultID, second.ID, third.ID}))

	return s, now, second.ID, third.ID
}

func chosen(t *testing.T, s *Store, wanted ...string) string {
	t.Helper()
	c, err := s.Choose(claude, wanted, false, "")
	require.NoError(t, err)

	return c.ID
}

func TestUse_MovesTheBotsWhoseListIsEmptyOrNamesTheAccount(t *testing.T) {
	s, _, b, c := threeAccounts(t)
	require.NoError(t, s.Use(claude, c))
	assert.Equal(t, c, chosen(t, s))
	assert.Equal(t, c, chosen(t, s, b, c), "whatever the order of its list")
	assert.Equal(t, b, chosen(t, s, b, DefaultID), "the person left the account out of its list")
	for on, follows := range map[string]bool{c: true, b: false} {
		got, err := s.Follows(claude, []string{on})
		require.NoError(t, err)
		assert.Equal(t, follows, got)
	}

	require.NoError(t, s.SetOrder(claude, []string{b, c, DefaultID}))
	use, err := s.InUse(claude)
	require.NoError(t, err)
	assert.Equal(t, c, use, "an order chooses no account in use")
	require.NoError(t, s.Remove(claude, c))
	assert.Equal(t, b, chosen(t, s))
}

func TestUse_RefusesAnAccountNoBotCanRunOn(t *testing.T) {
	s, _, b, _ := threeAccounts(t)
	require.NoError(t, s.Expire(claude, b))
	require.ErrorIs(t, s.Use(claude, b), ErrInvalid)
	require.ErrorIs(t, s.Use(claude, "nope"), ErrNotFound)
	assert.Equal(t, DefaultID, chosen(t, s))
}

func TestChoose_GoesOnInsideABotsOwnListAloneAndComesBackWhenTheLimitEnds(t *testing.T) {
	s, now, b, c := threeAccounts(t)
	require.NoError(t, s.SetAuto(new(true), new(true), false))
	require.NoError(t, s.Use(claude, b))
	require.NoError(t, s.Rest(claude, b, t0.Add(time.Hour)))
	assert.Equal(t, DefaultID, chosen(t, s))
	assert.Equal(t, c, chosen(t, s, b, c))
	assert.Empty(t, chosen(t, s, b), "it has no other of its own")

	require.NoError(t, s.Rest(claude, c, t0.Add(30*time.Minute)))
	choice, err := s.Choose(claude, []string{b, c}, false, "")
	require.NoError(t, err)
	assert.Empty(t, choice.ID)
	assert.Equal(t, t0.Add(30*time.Minute), *choice.ResumesAt, "the first of them to be back")
	*now = t0.Add(time.Hour)
	assert.Equal(t, b, chosen(t, s, b, c))
	assert.Equal(t, b, chosen(t, s))
}

func TestSettle_KeepsWhatThePersonChoseAndElseTheFirstThatWasSignedIn(t *testing.T) {
	s, _, b, c := threeAccounts(t)
	require.NoError(t, s.Settle(claude, nil))
	assert.Equal(t, DefaultID, chosen(t, s))
	require.NoError(t, s.Settle(claude, []string{c, b}))
	assert.Equal(t, b, chosen(t, s))
	require.NoError(t, s.Settle(claude, []string{DefaultID, b, c}))
	assert.Equal(t, b, chosen(t, s), "a later sign-in moves no Bot")
	require.NoError(t, s.Remove(claude, b))
	require.NoError(t, s.Settle(claude, []string{c}))
	assert.Equal(t, c, chosen(t, s))
}

func TestSwitching_ClaudeIsOnWhereNoOlderDaemonRanIt_ACCT11(t *testing.T) {
	cases := []struct {
		name                 string
		file                 string
		claude, codex, unset bool
	}{
		{name: "a new place", claude: true},
		{name: "an older file of codex alone", file: `{"inUse":{"codex":{"account":"a"}}}`, claude: true},
		{name: "an older file with the switch never on or turned off", file: `{"inUse":{"claude-code":{"account":"a"}}}`, unset: true},
		{name: "an older file with the switch on", file: `{"auto":true,"inUse":{"claude-code":{"account":"a"}}}`, claude: true, codex: true},
		{name: "a file that cannot be read", file: `{`, unset: true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.file != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "switching.json"), []byte(tt.file), 0o600))
			}
			s := Open(time.Now).WithLogins(dir, t.TempDir())

			assert.Equal(t, tt.claude, s.Auto("claude-code"))
			assert.Equal(t, tt.codex, s.Auto("codex"))
			assert.Equal(t, tt.unset, s.ClaudeUnset())
		})
	}
}

func TestSetAuto_AnAnswerThatComesLateUndoesNoLaterChoice_ACCT11(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "switching.json"), []byte(`{"inUse":{"claude-code":{"account":"a"}}}`), 0o600))
	s := Open(time.Now).WithLogins(dir, t.TempDir())
	require.NoError(t, s.SetAuto(nil, new(false), false))
	assert.True(t, s.ClaudeUnset(), "a write of another engine's sets nothing of claude")

	require.NoError(t, s.SetAuto(new(false), nil, false))
	require.NoError(t, s.SetAuto(new(true), nil, true))

	assert.False(t, s.Auto("claude-code"))
	raw, err := os.ReadFile(filepath.Join(dir, "switching.json"))
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"auto":false`, "what an older daemon reads")
}
