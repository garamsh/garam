package hostworkspace

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// jwt is an unsigned token naming sub, as the tests' stand-in for an engine's.
func jwt(sub string) string {
	enc := base64.RawURLEncoding.EncodeToString
	return enc([]byte(`{"alg":"none"}`)) + "." + enc([]byte(`{"iss":"https://auth.example","sub":"`+sub+`"}`)) + "." + enc([]byte("sig"))
}

// authOf is Codex's auth.json for the account sub with the refresh token, whose account_id field
// names the owner whatever the tokens say, as a process that writes the file can make it.
func authOf(sub, refresh string) string {
	return `{"tokens":{"account_id":"owner","id_token":"` + jwt(sub) + `","refresh_token":"` + refresh + `"}}`
}

var codexAuth = authOf("owner", "r1")

// aStore makes a Codex login store with the auth content, and a data folder of a workspace, and
// answers the login.
func aStore(t *testing.T, auth string) *EngineLogin {
	t.Helper()
	store := filepath.Join(t.TempDir(), "codex")
	require.NoError(t, os.Mkdir(store, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(store, "auth.json"), []byte(auth), 0o600))
	// Extra files in the store are never copied out of it.
	require.NoError(t, os.WriteFile(filepath.Join(store, "config.toml"), []byte("model='x'"), 0o600))
	l := &EngineLogin{Harness: "codex", Store: store, Path: ".codex", Files: []string{"auth.json"}, Account: CodexAccount}
	account, err := CodexAccount(store)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(store, accountFile), []byte(account), 0o600))
	return l
}

const rel = ".home/.codex"

// assertStripped is that the file is a workspace's copy of codexAuth: its tokens, its refresh token
// emptied.
func assertStripped(t *testing.T, path string) {
	t.Helper()
	var got struct {
		Tokens struct {
			AccountID string `json:"account_id"`
			IDToken   string `json:"id_token"`
			Refresh   string `json:"refresh_token"`
		} `json:"tokens"`
	}
	require.NoError(t, json.Unmarshal([]byte(readFile(t, path)), &got))
	assert.Equal(t, jwt("owner"), got.Tokens.IDToken)
	assert.Equal(t, "owner", got.Tokens.AccountID)
	assert.Empty(t, got.Tokens.Refresh, "a workspace's copy holds no refresh token")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

func TestSeedLogin_CopiesTheLoginFileAloneWithPrivateModes(t *testing.T) {
	l := aStore(t, codexAuth)
	data := t.TempDir()
	err := seedLogin(l, data, rel)
	require.NoError(t, err)

	dst := filepath.Join(data, rel)
	assertStripped(t, filepath.Join(dst, "auth.json"))
	assert.NoFileExists(t, filepath.Join(dst, "config.toml"), "only the login file is copied")
	info, _ := os.Stat(filepath.Join(dst, "auth.json"))
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, _ = os.Stat(dst)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
}

func TestSeedLogin_ReplacesTheLoginFileAndKeepsTheWorkspacesOwnFiles(t *testing.T) {
	l := aStore(t, codexAuth)
	data := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(data, rel), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "history.jsonl"), []byte("its own"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(data, rel, "auth.json"), []byte("old"), 0o600))
	err := seedLogin(l, data, rel)
	require.NoError(t, err)
	assert.Equal(t, "its own", readFile(t, filepath.Join(data, rel, "history.jsonl")), "the engine's own files stay")
	assertStripped(t, filepath.Join(data, rel, "auth.json"))
}

func TestSeedLogin_DoesNotWriteThroughALinkAtTheLoginFile(t *testing.T) {
	l := aStore(t, codexAuth)
	target := filepath.Join(t.TempDir(), "victim")
	require.NoError(t, os.WriteFile(target, []byte("owner file"), 0o600))
	data := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(data, rel), 0o700))
	require.NoError(t, os.Symlink(target, filepath.Join(data, rel, "auth.json")))
	err := seedLogin(l, data, rel)
	require.NoError(t, err)
	assert.Equal(t, "owner file", readFile(t, target))
	assertStripped(t, filepath.Join(data, rel, "auth.json"))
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
			err := seedLogin(l, data, rel)
			require.NoError(t, err)
			assert.Equal(t, "owner file", readFile(t, keep), "what the link led to is untouched")
			assert.NoFileExists(t, filepath.Join(outside, "auth.json"), "no login is written through the link")
			assertStripped(t, filepath.Join(data, rel, "auth.json"))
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
	err := seedLogin(l, data, rel)
	assert.Error(t, err)
	assert.NoDirExists(t, filepath.Join(data, rel))
}

func TestRecoverStore_PutsTheOldStoreBackAfterACrashedSwap(t *testing.T) {
	l := aStore(t, codexAuth)
	require.NoError(t, os.Rename(l.Store, l.Store+".old"))
	err := seedLogin(l, t.TempDir(), rel)
	require.NoError(t, err)
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")))
}

func TestOpencodeAccount_ReadsTheAccessTokensClaimsNotTheAccountIDField(t *testing.T) {
	write := func(content string) string {
		d := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(d, "auth.json"), []byte(content), 0o600))
		return d
	}
	oauth := func(sub, accountID string) string {
		return `[{"id":"a","integrationID":"openai","label":"l","active":true,"value":{"type":"oauth","methodID":"chatgpt-headless","accountId":"` + accountID + `","access":"` + jwt(sub) + `","refresh":"x","expires":1}}]`
	}
	a, err := OpencodeAccount(write(oauth("owner", "a1")))
	require.NoError(t, err)
	same, _ := OpencodeAccount(write(oauth("owner", "a1")))
	assert.Equal(t, a, same)
	forged, _ := OpencodeAccount(write(oauth("attacker", "a1")))
	assert.NotEqual(t, a, forged, "another account's tokens under the same accountId field are another account")
	added, _ := OpencodeAccount(write(`[{"integrationID":"openai","value":{"type":"oauth","access":"` + jwt("owner") + `"}},{"integrationID":"anthropic","value":{"type":"key","key":"k"}}]`))
	assert.NotEqual(t, a, added)
	assert.NotContains(t, added, "k\n", "an API key is digested")
	for _, empty := range []string{`[]`, `{}`, `{"openai":{"type":"oauth","access":"` + jwt("owner") + `"}}`, `[{"value":{"type":"key","key":"k"}}]`} {
		_, err = OpencodeAccount(write(empty))
		assert.Error(t, err, empty)
	}
	// An OAuth entry whose token proves no account is refused, naming the entry and no value.
	_, err = OpencodeAccount(write(`[{"integrationID":"anthropic","value":{"type":"oauth","access":"secret-token","accountId":"a1"}}]`))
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

func TestImportLogin_RecordsTheAccountOutsideEveryWorkspacesCopy(t *testing.T) {
	from := filepath.Join(t.TempDir(), ".codex")
	require.NoError(t, os.Mkdir(from, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(from, "auth.json"), []byte(codexAuth), 0o600))
	dir := filepath.Join(t.TempDir(), "engines")
	require.NoError(t, ImportLogin("codex", from, dir))

	want, err := CodexAccount(from)
	require.NoError(t, err)
	assert.Equal(t, want, readFile(t, filepath.Join(dir, "codex", accountFile)))

	l := &EngineLogin{Harness: "codex", Store: filepath.Join(dir, "codex"), Path: ".codex", Files: []string{"auth.json"}, Account: CodexAccount}
	data := t.TempDir()
	err = seedLogin(l, data, rel)
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(data, rel, accountFile), "the record is never copied into a workspace")
}

func TestReadLogin_AnswersTheStoresDigestAndAccountAndRefusesWhatIsNoLogin(t *testing.T) {
	dir := t.TempDir()
	_, _, err := ReadLogin("codex", dir)
	require.ErrorIs(t, err, ErrNoLogin)
	_, _, err = ReadLogin("agy", dir)
	require.Error(t, err)

	l := aStore(t, codexAuth)
	storeDir := filepath.Dir(l.Store)
	digest, account, err := ReadLogin("codex", storeDir)
	require.NoError(t, err)
	assert.NotEmpty(t, digest)
	assert.Contains(t, account, "owner")
	assert.NotContains(t, digest+account, "r1", "no token reaches the answer")

	require.NoError(t, os.WriteFile(filepath.Join(l.Store, "auth.json"), []byte(authOf("owner", "r2")), 0o600))
	changed, _, err := ReadLogin("codex", storeDir)
	require.NoError(t, err)
	assert.NotEqual(t, digest, changed, "a refreshed login has another digest")

	require.NoError(t, os.WriteFile(filepath.Join(l.Store, "auth.json"), []byte(`{}`), 0o600))
	_, _, err = ReadLogin("codex", storeDir)
	require.Error(t, err)
	require.NoError(t, os.Remove(filepath.Join(l.Store, "auth.json")))
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(l.Store, "auth.json")))
	_, _, err = ReadLogin("codex", storeDir)
	require.Error(t, err, "a link is refused")
}

func TestLoginCopy_SeedsAPrivateCopyWithoutARefreshToken(t *testing.T) {
	l := aStore(t, codexAuth)
	storeDir := filepath.Dir(l.Store)
	home := t.TempDir()
	c, err := NewLoginCopy("codex", storeDir, home)
	require.NoError(t, err)
	assertStripped(t, filepath.Join(c.Dir(), "auth.json"))
	assert.NoFileExists(t, filepath.Join(c.Dir(), "config.toml"), "only the login files are copied")
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(l.Store, "auth.json")), "the store keeps its refresh token")

	_, err = NewLoginCopy("agy", storeDir, home)
	require.Error(t, err)
}

func TestImportLoginFrom_ImportsAnEngineFolder(t *testing.T) {
	from := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(from, "auth.json"), []byte(codexAuth), 0o600))
	store := t.TempDir()
	require.NoError(t, ImportLoginFrom("codex", from, store))
	assert.Equal(t, codexAuth, readFile(t, filepath.Join(store, "codex", "auth.json")))
}

func TestSeedLogin_ALiveCopySwappedForALinkIsReplacedAndNothingBehindItTouched(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "auth.json")
	require.NoError(t, os.WriteFile(victim, []byte("owner file"), 0o600))
	l := aStore(t, codexAuth)
	data := t.TempDir()
	require.NoError(t, seedLogin(l, data, rel))

	// The workspace's process swaps the engine folder for a link to a folder of the host's, as the
	// daemon's next renewal is about to rewrite the copy.
	require.NoError(t, os.RemoveAll(filepath.Join(data, rel)))
	require.NoError(t, os.Symlink(outside, filepath.Join(data, rel)))
	require.NoError(t, seedLogin(l, data, rel))

	assert.Equal(t, "owner file", readFile(t, victim))
	info, err := os.Lstat(filepath.Join(data, rel))
	require.NoError(t, err)
	assert.True(t, info.IsDir(), "the link itself was replaced by a folder")
	assertStripped(t, filepath.Join(data, rel, "auth.json"))

	// The same for the home folder, and for a file where a folder belongs.
	require.NoError(t, os.RemoveAll(filepath.Join(data, ".home")))
	require.NoError(t, os.Symlink(outside, filepath.Join(data, ".home")))
	require.NoError(t, seedLogin(l, data, rel))
	assert.Equal(t, "owner file", readFile(t, victim))
	assert.NoDirExists(t, filepath.Join(outside, ".codex"))
	require.NoError(t, os.RemoveAll(filepath.Join(data, ".home")))
	require.NoError(t, os.WriteFile(filepath.Join(data, ".home"), []byte("x"), 0o600))
	require.NoError(t, seedLogin(l, data, rel))
	assertStripped(t, filepath.Join(data, rel, "auth.json"))
}

func TestPlaceLogin_RefusesAFolderAtAFilesNameAndLeavesNoTempFile(t *testing.T) {
	data := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(data, "a", "auth.json", "inner"), 0o700))
	err := placeLogin(data, "a", map[string][]byte{"auth.json": []byte("x")})
	require.Error(t, err)
	entries, _ := os.ReadDir(filepath.Join(data, "a"))
	assert.Len(t, entries, 1, "no staged file stays behind")
}
