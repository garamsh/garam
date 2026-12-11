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

// aStore makes a Codex login store with the auth content and answers its login.
func aStore(t *testing.T, auth string) *EngineLogin {
	t.Helper()
	store := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.Mkdir(store, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(store, "auth.json"), []byte(auth), 0o600))
	return &EngineLogin{Store: store, Path: ".codex", Account: CodexAccount}
}

func TestSeedLogin_CopiesTheStoreWithPrivateModes(t *testing.T) {
	l := aStore(t, codexAuth)
	dst := filepath.Join(t.TempDir(), "home", ".codex")
	require.NoError(t, seedLogin(l, dst))

	got, err := os.ReadFile(filepath.Join(dst, "auth.json"))
	require.NoError(t, err)
	assert.Equal(t, codexAuth, string(got))
	info, _ := os.Stat(filepath.Join(dst, "auth.json"))
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, _ = os.Stat(dst)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestSeedLogin_ReplacesWhatTheCopyHeld(t *testing.T) {
	l := aStore(t, codexAuth)
	dst := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, os.MkdirAll(dst, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dst, "stale"), []byte("x"), 0o600))
	require.NoError(t, seedLogin(l, dst))
	assert.NoFileExists(t, filepath.Join(dst, "stale"))
}

func TestSeedLogin_RefusesAStoreThatHoldsALink(t *testing.T) {
	l := aStore(t, codexAuth)
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(l.Store, "link")))
	dst := filepath.Join(t.TempDir(), ".codex")
	assert.Error(t, seedLogin(l, dst))
	assert.NoDirExists(t, dst)
}

func TestWriteBack_StoresARefreshedLoginOfTheSameAccount(t *testing.T) {
	l := aStore(t, codexAuth)
	src := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, seedLogin(l, src))
	refreshed := `{"tokens":{"account_id":"acct-1","refresh_token":"r2"}}`
	require.NoError(t, os.WriteFile(filepath.Join(src, "auth.json"), []byte(refreshed), 0o600))

	require.NoError(t, writeBack(l, src))
	got, _ := os.ReadFile(filepath.Join(l.Store, "auth.json"))
	assert.Equal(t, refreshed, string(got))
	assert.NoDirExists(t, l.Store+".staged")
	assert.NoDirExists(t, l.Store+".old")
}

func TestWriteBack_RefusesAnotherAccount(t *testing.T) {
	l := aStore(t, codexAuth)
	src := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, seedLogin(l, src))
	other := `{"tokens":{"account_id":"acct-2","refresh_token":"evil"}}`
	require.NoError(t, os.WriteFile(filepath.Join(src, "auth.json"), []byte(other), 0o600))

	assert.ErrorIs(t, writeBack(l, src), ErrAccountChanged)
	got, _ := os.ReadFile(filepath.Join(l.Store, "auth.json"))
	assert.Equal(t, codexAuth, string(got), "the store is as it was")
	assert.NoDirExists(t, l.Store+".staged")
}

func TestWriteBack_RefusesACopyWithNoLogin(t *testing.T) {
	l := aStore(t, codexAuth)
	src := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, os.Mkdir(src, 0o700))
	assert.ErrorIs(t, writeBack(l, src), ErrAccountChanged)
}

func TestWriteBack_RefusesALinkInTheCopyAndFollowsNone(t *testing.T) {
	l := aStore(t, codexAuth)
	outside := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(outside, []byte("owner secret"), 0o600))
	src := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, seedLogin(l, src))
	require.NoError(t, os.Symlink(outside, filepath.Join(src, "extra")))

	assert.Error(t, writeBack(l, src))
	got, _ := os.ReadFile(filepath.Join(l.Store, "auth.json"))
	assert.Equal(t, codexAuth, string(got))
	assert.NoFileExists(t, filepath.Join(l.Store, "extra"))

	// The copy's auth file replaced by a link to another file is refused too.
	require.NoError(t, os.Remove(filepath.Join(src, "extra")))
	require.NoError(t, os.Remove(filepath.Join(src, "auth.json")))
	other := filepath.Join(t.TempDir(), "auth.json")
	require.NoError(t, os.WriteFile(other, []byte(codexAuth), 0o600))
	require.NoError(t, os.Symlink(other, filepath.Join(src, "auth.json")))
	assert.Error(t, writeBack(l, src))
}

func TestWriteBack_RefusesACopyPastTheLimits(t *testing.T) {
	l := aStore(t, codexAuth)
	src := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, seedLogin(l, src))
	require.NoError(t, os.WriteFile(filepath.Join(src, "big"), make([]byte, maxLoginBytes+1), 0o600))
	assert.Error(t, writeBack(l, src))
	got, _ := os.ReadFile(filepath.Join(l.Store, "auth.json"))
	assert.Equal(t, codexAuth, string(got))
}

func TestWriteBack_WithNoAccountReaderWritesNothing(t *testing.T) {
	l := aStore(t, codexAuth)
	l.Account = nil
	src := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, os.Mkdir(src, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(src, "auth.json"), []byte("{}"), 0o600))
	require.NoError(t, writeBack(l, src))
	got, _ := os.ReadFile(filepath.Join(l.Store, "auth.json"))
	assert.Equal(t, codexAuth, string(got))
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
	cfg.Engines = map[string]Engine{"codex": {Entrypoint: []string{"/a"}, Login: &EngineLogin{Store: "/s", Path: "../etc"}}}
	_, err = New(cfg)
	assert.Error(t, err)
}

func TestCreate_RefusesAHarnessThatHasNoAdapter(t *testing.T) {
	p := &Provider{cfg: Config{Engines: map[string]Engine{"codex": {Entrypoint: []string{"/a"}}}}}
	_, _, err := p.Create(t.Context(), "w", v1alpha1.Spec{Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, Labels: map[string]string{HarnessLabel: "pi"}})
	assert.ErrorIs(t, err, v1alpha1.ErrUnsupported)
}

func TestImportLogin_CopiesTheOwnersLoginAndRefusesWhatIsNotOne(t *testing.T) {
	from := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, os.Mkdir(from, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(from, "auth.json"), []byte(codexAuth), 0o644))
	dir := filepath.Join(t.TempDir(), "engines")

	require.NoError(t, ImportLogin("codex", from, dir))
	info, err := os.Stat(filepath.Join(dir, "codex", "auth.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.NotContains(t, dir, "opencode")
	assert.NoDirExists(t, filepath.Join(dir, "opencode"), "one harness's import makes no other's store")

	assert.Error(t, ImportLogin("claude-code", from, dir), "claude-code's login is the daemon's own")
	empty := t.TempDir()
	assert.Error(t, ImportLogin("codex", empty, dir), "no login there")
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(from, "link")))
	assert.Error(t, ImportLogin("codex", from, dir))
	got, _ := os.ReadFile(filepath.Join(dir, "codex", "auth.json"))
	assert.Equal(t, codexAuth, string(got), "a refused import leaves the store")
}
