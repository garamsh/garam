package hostworkspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func aTokenIn(t *testing.T, token string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "oauth-token"), []byte(token), 0o600))

	return dir
}

var tokenA, tokenB = "sk-ant-oat01-" + strings.Repeat("Aa1_-", 8), "sk-ant-oat01-" + strings.Repeat("Bb2_-", 8)

func TestClaudeAccount_IsADigestOfTheTokenAndShowsNoPartOfIt(t *testing.T) {
	a, err := ClaudeAccount(aTokenIn(t, tokenA))
	require.NoError(t, err)
	again, err := ClaudeAccount(aTokenIn(t, tokenA+"\n"))
	require.NoError(t, err)
	other, err := ClaudeAccount(aTokenIn(t, tokenB))
	require.NoError(t, err)

	assert.Equal(t, a, again, "a line end is not part of the token")
	assert.NotEqual(t, a, other)
	assert.NotContains(t, a, "sk-ant")
	assert.NotContains(t, a, tokenA[13:])
}

func TestClaudeAccount_RefusesWhatIsNoTokenOrALinkWithoutNamingIt(t *testing.T) {
	for name, content := range map[string]string{"empty": "", "no shape": "not-a-token", "two": tokenA + " " + tokenB, "too long": "sk-ant-oat01-" + strings.Repeat("a", 5000)} {
		_, err := ClaudeAccount(aTokenIn(t, content))
		require.Error(t, err, name)
		assert.NotContains(t, err.Error(), "sk-ant-oat01-a", name)
	}
	dir := t.TempDir()
	require.NoError(t, os.Symlink(filepath.Join(aTokenIn(t, tokenA), "oauth-token"), filepath.Join(dir, "oauth-token")))
	_, err := ClaudeAccount(dir)
	assert.Error(t, err, "a link is not followed")
	_, err = ClaudeAccount(t.TempDir())
	assert.Error(t, err)
}

func TestImportAccount_KeepsAClaudeTokenAloneAtMode0600AndReplacesItWhole(t *testing.T) {
	accounts := filepath.Join(t.TempDir(), "accounts")
	require.NoError(t, ImportAccount(ClaudeHarness, aTokenIn(t, tokenA), accounts, "one"))
	require.NoError(t, ImportAccount(ClaudeHarness, aTokenIn(t, tokenB+"\n"), accounts, "one"))

	entries, err := os.ReadDir(filepath.Join(accounts, "one"))
	require.NoError(t, err)
	require.Len(t, entries, 1, "no refresh token and no account record beside the token")
	assert.Equal(t, "oauth-token", entries[0].Name())
	raw, err := os.ReadFile(filepath.Join(accounts, "one", "oauth-token"))
	require.NoError(t, err)
	assert.Equal(t, tokenB, string(raw))
	info, err := os.Stat(filepath.Join(accounts, "one", "oauth-token"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	folder, err := os.Stat(filepath.Join(accounts, "one"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), folder.Mode().Perm())
	assert.NoDirExists(t, filepath.Join(accounts, "one.import"))
	assert.NoDirExists(t, filepath.Join(accounts, "one.old"))

	assert.Error(t, ImportAccount(ClaudeHarness, aTokenIn(t, "bad"), accounts, "two"))
	assert.NoDirExists(t, filepath.Join(accounts, "two"))
	assert.Error(t, ImportAccount(ClaudeHarness, aTokenIn(t, tokenA), accounts, "../x"))
	assert.Error(t, ImportAccount(ClaudeHarness, aTokenIn(t, tokenA), accounts, "a.b"))
}

func TestAccountHarness_NamesTheEnginesAndClaudeAlone(t *testing.T) {
	for _, h := range []string{"codex", "opencode", "claude-code"} {
		assert.True(t, AccountHarness(h), h)
	}
	assert.False(t, AccountHarness("antigravity"))
}
