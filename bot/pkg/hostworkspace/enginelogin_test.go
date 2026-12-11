package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const codexAuth = `{"tokens":{"account_id":"acct-1","refresh_token":"r1"}}`

// aStore makes a Codex login store with the auth content, and a data folder of a workspace, and
// answers the login.
func aStore(t *testing.T, auth string) *EngineLogin {
	t.Helper()
	store := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.Mkdir(store, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(store, "auth.json"), []byte(auth), 0o600))
	// Extra files in the store are never copied out of it.
	require.NoError(t, os.WriteFile(filepath.Join(store, "config.toml"), []byte("model='x'"), 0o600))
	return &EngineLogin{Store: store, Path: ".codex", Files: []string{"auth.json"}, Account: CodexAccount}
}

const rel = ".home/.codex"

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

func TestSeedLogin_CopiesTheLoginFileAloneWithPrivateModes(t *testing.T) {
	l := aStore(t, codexAuth)
	data := t.TempDir()
	_, err := seedLogin(l, data, rel)
	require.NoError(t, err)

	dst := filepath.Join(data, rel)
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(dst, "auth.json")))
	assert.NoFileExists(t, filepath.Join(dst, "config.toml"), "only the login file is copied")
	info, _ := os.Stat(filepath.Join(dst, "auth.json"))
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, _ = os.Stat(dst)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestSeedLogin_ReplacesWhatTheCopyHeld(t *testing.T) {
	l := aStore(t, codexAuth)
	data := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(data, rel), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "stale"), []byte("x"), 0o600))
	_, err := seedLogin(l, data, rel)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(data, rel, "stale"))
}

func TestSeedLogin_FollowsNoLinkAWorkspacePlanted(t *testing.T) {
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep")
	require.NoError(t, os.WriteFile(keep, []byte("owner file"), 0o600))
	for name, plant := range map[string]func(data string){
		"the home is a link": func(data string) { require.NoError(t, os.Symlink(outside, filepath.Join(data, ".home"))) },
		"the engine folder is a link": func(data string) {
			require.NoError(t, os.Mkdir(filepath.Join(data, ".home"), 0o700))
			require.NoError(t, os.Symlink(outside, filepath.Join(data, rel)))
		},
	} {
		t.Run(name, func(t *testing.T) {
			l := aStore(t, codexAuth)
			data := t.TempDir()
			plant(data)
			_, err := seedLogin(l, data, rel)
			require.NoError(t, err)
			assert.Equal(t, "owner file", readFile(t, keep), "what the link led to is untouched")
			assert.NoFileExists(t, filepath.Join(outside, "auth.json"), "no login is written through the link")
			assert.Equal(t, codexAuth, readFile(t, filepath.Join(data, rel, "auth.json")), "the copy is a real folder")
			info, err := os.Lstat(filepath.Join(data, rel))
			require.NoError(t, err)
			assert.True(t, info.IsDir())
		})
	}
}

func TestSeedLogin_RefusesAStoreWhoseLoginFileIsALink(t *testing.T) {
	l := aStore(t, codexAuth)
	require.NoError(t, os.Remove(filepath.Join(l.Store, "auth.json")))
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(l.Store, "auth.json")))
	data := t.TempDir()
	_, err := seedLogin(l, data, rel)
	assert.Error(t, err)
	assert.NoDirExists(t, filepath.Join(data, rel))
}

// seeded makes a workspace's copy of l under a data folder and answers both.
func seeded(t *testing.T, l *EngineLogin) (string, string) {
	t.Helper()
	data := t.TempDir()
	digest, err := seedLogin(l, data, rel)
	require.NoError(t, err)
	return data, digest
}

func TestWriteBack_StoresARefreshedLoginOfTheSameAccountAndNothingElse(t *testing.T) {
	l := aStore(t, codexAuth)
	data, digest := seeded(t, l)
	refreshed := `{"tokens":{"account_id":"acct-1","refresh_token":"r2"}}`
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "auth.json"), []byte(refreshed), 0o600))
	// A session transcript and a configuration the engine wrote are not the login.
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "history.jsonl"), []byte("private chat"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "config.toml"), []byte("mcp = 'evil'"), 0o600))

	require.NoError(t, writeBack(l, data, rel, digest))
	assert.Equal(t, refreshed, readFile(t, filepath.Join(l.Store, "auth.json")))
	assert.NoFileExists(t, filepath.Join(l.Store, "history.jsonl"))
	assert.NoFileExists(t, filepath.Join(l.Store, "config.toml"), "the store holds the login files alone")
}

func TestWriteBack_IsRefusedWhereTheStoreMovedSinceTheSeed(t *testing.T) {
	l := aStore(t, codexAuth)
	data, digest := seeded(t, l)
	// Another workspace refreshed and wrote back first.
	newer := `{"tokens":{"account_id":"acct-1","refresh_token":"r-newer"}}`
	require.NoError(t, os.WriteFile(filepath.Join(l.Store, "auth.json"), []byte(newer), 0o600))
	stale := `{"tokens":{"account_id":"acct-1","refresh_token":"r-stale"}}`
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "auth.json"), []byte(stale), 0o600))

	assert.ErrorIs(t, writeBack(l, data, rel, digest), ErrStoreMoved)
	assert.Equal(t, newer, readFile(t, filepath.Join(l.Store, "auth.json")), "the newer login is kept")
}

func TestWriteBack_WritesNothingForACopyNoChangeWasMadeTo(t *testing.T) {
	l := aStore(t, codexAuth)
	data, digest := seeded(t, l)
	before, _ := os.Stat(l.Store)
	require.NoError(t, writeBack(l, data, rel, digest))
	after, _ := os.Stat(l.Store)
	assert.True(t, os.SameFile(before, after), "the store folder is not replaced")
}

func TestWriteBack_RefusesAnotherAccountOrNoLogin(t *testing.T) {
	for name, content := range map[string]string{
		"another account": `{"tokens":{"account_id":"acct-2","refresh_token":"evil"}}`,
		"no login":        `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			l := aStore(t, codexAuth)
			data, digest := seeded(t, l)
			require.NoError(t, os.WriteFile(filepath.Join(data, rel, "auth.json"), []byte(content), 0o600))
			assert.ErrorIs(t, writeBack(l, data, rel, digest), ErrAccountChanged)
			assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")), "the store is as it was")
			assert.NoDirExists(t, l.Store+".writeback")
		})
	}
}

func TestWriteBack_FollowsNoLinkAndReadsNothingOutsideTheCopy(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "auth.json")
	require.NoError(t, os.WriteFile(secret, []byte(`{"tokens":{"account_id":"acct-1","refresh_token":"stolen"}}`), 0o600))
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "auth.json"), []byte(`{"tokens":{"account_id":"acct-1","refresh_token":"from-a-linked-folder"}}`), 0o600))

	t.Run("the login file is a link", func(t *testing.T) {
		l := aStore(t, codexAuth)
		data, digest := seeded(t, l)
		require.NoError(t, os.Remove(filepath.Join(data, rel, "auth.json")))
		require.NoError(t, os.Symlink(secret, filepath.Join(data, rel, "auth.json")))
		assert.Error(t, writeBack(l, data, rel, digest))
		assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
	})
	t.Run("the engine folder is a link", func(t *testing.T) {
		l := aStore(t, codexAuth)
		data, digest := seeded(t, l)
		require.NoError(t, os.RemoveAll(filepath.Join(data, rel)))
		require.NoError(t, os.Symlink(outside, filepath.Join(data, rel)))
		assert.Error(t, writeBack(l, data, rel, digest))
		assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
	})
	t.Run("the home is a link", func(t *testing.T) {
		l := aStore(t, codexAuth)
		data, digest := seeded(t, l)
		require.NoError(t, os.RemoveAll(filepath.Join(data, ".home")))
		require.NoError(t, os.MkdirAll(filepath.Join(outside, ".codex"), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(outside, ".codex", "auth.json"), []byte(`{"tokens":{"account_id":"acct-1","refresh_token":"x"}}`), 0o600))
		require.NoError(t, os.Symlink(outside, filepath.Join(data, ".home")))
		assert.Error(t, writeBack(l, data, rel, digest))
		assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
	})
}

func TestWriteBack_RefusesALoginFilePastTheLimit(t *testing.T) {
	l := aStore(t, codexAuth)
	data, digest := seeded(t, l)
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "auth.json"), make([]byte, maxLoginBytes+1), 0o600))
	assert.Error(t, writeBack(l, data, rel, digest))
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
}

func TestWriteBack_WithNoAccountReaderWritesNothing(t *testing.T) {
	l := aStore(t, codexAuth)
	l.Account = nil
	data, digest := seeded(t, l)
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "auth.json"), []byte("{}"), 0o600))
	require.NoError(t, writeBack(l, data, rel, digest))
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
}

func TestRecoverStore_PutsTheOldStoreBackAfterACrashedSwap(t *testing.T) {
	l := aStore(t, codexAuth)
	require.NoError(t, os.Rename(l.Store, l.Store+".old"))
	_, err := seedLogin(l, t.TempDir(), rel)
	require.NoError(t, err)
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
}

func TestOpencodeAccount_ChangesWithAProviderOrAnAccount(t *testing.T) {
	write := func(content string) string {
		d := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(d, "auth.json"), []byte(content), 0o600))
		return d
	}
	a, err := OpencodeAccount(write(`{"openai":{"type":"oauth","accountId":"a1","refresh":"x"}}`))
	require.NoError(t, err)
	same, _ := OpencodeAccount(write(`{"openai":{"type":"oauth","accountId":"a1","refresh":"y"}}`))
	assert.Equal(t, a, same, "a rotated token is the same account")
	other, _ := OpencodeAccount(write(`{"openai":{"type":"oauth","accountId":"a2","refresh":"y"}}`))
	assert.NotEqual(t, a, other)
	added, _ := OpencodeAccount(write(`{"openai":{"type":"oauth","accountId":"a1"},"anthropic":{"type":"api","key":"k"}}`))
	assert.NotEqual(t, a, added)
	assert.NotContains(t, added, "k\n", "an API key is digested")
	_, err = OpencodeAccount(write(`{}`))
	assert.Error(t, err)
	// An OAuth entry with no account id proves nothing, so it is refused, and says which entry.
	_, err = OpencodeAccount(write(`{"anthropic":{"type":"oauth","refresh":"secret-token"}}`))
	require.ErrorContains(t, err, "anthropic")
	assert.NotContains(t, err.Error(), "secret-token")
}

func TestSandbox_GivesAHarnessNoOtherHarnessesLogin(t *testing.T) {
	claude := filepath.Join(t.TempDir(), "claude")
	codex := aStore(t, codexAuth)
	p := &Provider{cfg: Config{
		StateDir: t.TempDir(), RuntimeDir: t.TempDir(), Place: "pc", Entrypoint: []string{"/claude-adapter"}, LoginDir: claude,
		Engines: map[string]Engine{
			"codex":    {Entrypoint: []string{"/acp-adapter", "codex"}, Login: codex},
			"opencode": {Entrypoint: []string{"/acp-adapter", "opencode"}},
		},
	}}
	l := p.layout("w", false)

	cc := p.sandbox("w", v1alpha1.Spec{}, l)
	assert.Equal(t, []string{"/claude-adapter"}, cc.argv)
	assert.Contains(t, cc.binds, claude, "claude-code has its login")
	assert.NotContains(t, cc.binds, codex.Store)

	for _, h := range []string{"codex", "opencode"} {
		sb := p.sandbox("w", v1alpha1.Spec{Labels: map[string]string{HarnessLabel: h}}, l)
		assert.Equal(t, []string{"/acp-adapter", h}, sb.argv)
		assert.NotContains(t, sb.binds, claude, "%s gets no Claude login", h)
		assert.NotContains(t, sb.binds, codex.Store, "no store is bound into a workspace, %s's copy is in its own folder", h)
		for _, env := range sb.env {
			assert.NotContains(t, env, "CLAUDE_CODE_OAUTH_TOKEN_FILE")
		}
	}
}

func TestNew_RefusesAnEngineWithNoAdapterOrAnUnsafeLogin(t *testing.T) {
	base := func() Config {
		return Config{Place: "pc", StateDir: t.TempDir(), RuntimeDir: t.TempDir(), Entrypoint: []string{"/a"}}
	}
	cfg := base()
	cfg.Engines = map[string]Engine{"codex": {}}
	_, err := New(cfg)
	assert.ErrorContains(t, err, "no entrypoint")

	cfg = base()
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: []string{"/a"}, Login: &EngineLogin{Store: "/s", Path: "../etc", Files: []string{"auth.json"}}}}
	_, err = New(cfg)
	assert.Error(t, err)
}

func TestCreate_RefusesAHarnessThatHasNoAdapter(t *testing.T) {
	p := &Provider{cfg: Config{Engines: map[string]Engine{"codex": {Entrypoint: []string{"/a"}}}}}
	_, _, err := p.Create(t.Context(), "w", v1alpha1.Spec{Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, Labels: map[string]string{HarnessLabel: "pi"}})
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
}

func TestImportLogin_CopiesTheLoginFileAloneAndRefusesWhatIsNotOne(t *testing.T) {
	from := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, os.Mkdir(from, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(from, "auth.json"), []byte(codexAuth), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(from, "history.jsonl"), []byte("private chat"), 0o644))
	dir := filepath.Join(t.TempDir(), "engines")

	require.NoError(t, ImportLogin("codex", from, dir))
	info, err := os.Stat(filepath.Join(dir, "codex", "auth.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.NoFileExists(t, filepath.Join(dir, "codex", "history.jsonl"))
	assert.NoDirExists(t, filepath.Join(dir, "opencode"), "one harness's import makes no other's store")

	assert.Error(t, ImportLogin("claude-code", from, dir), "claude-code's login is the daemon's own")
	assert.Error(t, ImportLogin("antigravity", from, dir), "its login location is not known")
	assert.Error(t, ImportLogin("codex", t.TempDir(), dir), "no login there")

	require.NoError(t, os.Remove(filepath.Join(from, "auth.json")))
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(from, "auth.json")))
	assert.Error(t, ImportLogin("codex", from, dir))
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(dir, "codex", "auth.json")), "a refused import leaves the store")
}
