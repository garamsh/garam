package containerworkspace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/mount"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// accountsProvider is a provider that keeps Claude accounts: the login folder holds the account
// default, and ClaudeAccounts holds one further account named "second". The engine is never reached.
func accountsProvider(t *testing.T) (*Provider, string) {
	t.Helper()
	root := t.TempDir()
	login, accounts := filepath.Join(root, "login"), filepath.Join(root, "accounts")
	require.NoError(t, os.Mkdir(login, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(accounts, "second"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(login, LoginTokenFile), []byte("first-token"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(accounts, "second", LoginTokenFile), []byte("second-token"), 0o600))
	p, err := New(Config{
		Host: "unix:///nonexistent.sock", Place: "test", HelperImage: helperImage,
		LoginDir: login, LoginImage: spec().Image, ClaudeAccounts: accounts, TokenDir: filepath.Join(accounts, ".workspaces"),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = p.Close() })

	return p, root
}

func TestNew_RefusesAccountFoldersThatAreNotUsable(t *testing.T) {
	image := spec().Image
	for name, cfg := range map[string]Config{
		"accounts without a token folder": {LoginDir: "/var/lib/login", LoginImage: image, ClaudeAccounts: "/var/lib/accounts"},
		"a token folder without accounts": {LoginDir: "/var/lib/login", LoginImage: image, TokenDir: "/var/lib/accounts/.w"},
		"no login folder":                 {ClaudeAccounts: "/var/lib/accounts", TokenDir: "/var/lib/accounts/.w"},
		"a relative accounts folder":      {LoginDir: "/var/lib/login", LoginImage: image, ClaudeAccounts: "accounts", TokenDir: "/var/lib/accounts/.w"},
		"an unclean token folder":         {LoginDir: "/var/lib/login", LoginImage: image, ClaudeAccounts: "/var/lib/accounts", TokenDir: "/var/lib/accounts/../w"},
	} {
		cfg.Place, cfg.HelperImage = "test", helperImage
		_, err := New(cfg)
		assert.Error(t, err, name)
	}
}

func TestContainerFor_GivesAnAccountsWorkspaceItsTokenFolderAndNotTheLoginFolder(t *testing.T) {
	p, _ := accountsProvider(t)
	s := spec()

	config, host, err := p.containerFor("ws", s, "none")

	require.NoError(t, err)
	assert.Contains(t, config.Env, "CLAUDE_CODE_OAUTH_TOKEN_FILE=/claude-token/oauth-token")
	assert.Contains(t, host.Mounts, mount.Mount{Type: mount.TypeBind, Source: p.tokenFolder("ws"), Target: "/claude-token", ReadOnly: true})
	for _, m := range host.Mounts {
		assert.NotEqual(t, LoginPath, m.Target, "the whole login folder is not bound, so no account's token is in view")
		assert.NotEqual(t, p.cfg.LoginDir, m.Source)
	}
	assert.Equal(t, "true", config.Labels[labelToken])
	assert.True(t, strings.HasPrefix(p.tokenFolder("ws"), p.cfg.TokenDir+"/test/"), "outside the login folder and apart from another place's")
}

func TestPlaceToken_SeedsTheAccountTheLabelNamesAndReplacesItWhole(t *testing.T) {
	p, _ := accountsProvider(t)

	require.NoError(t, p.placeToken("ws", "", true))
	file := filepath.Join(p.tokenFolder("ws"), LoginTokenFile)
	got, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "first-token", string(got), "no label is the login folder's own token")
	dirInfo, err := os.Stat(p.tokenFolder("ws"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), dirInfo.Mode().Perm(), "the image's uid enters it")
	fileInfo, err := os.Stat(file)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), fileInfo.Mode().Perm(), "the image's uid reads it")
	parent, err := os.Stat(p.cfg.TokenDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), parent.Mode().Perm(), "the daemon's account alone reaches the folders")

	before, err := os.Stat(file)
	require.NoError(t, err)
	require.NoError(t, p.placeToken("ws", "second", false))
	got, err = os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "second-token", string(got))
	after, err := os.Stat(file)
	require.NoError(t, err)
	assert.False(t, os.SameFile(before, after), "the file is replaced by a rename, not written in place")
	entries, err := os.ReadDir(p.tokenFolder("ws"))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "the staged name is not left")
}

func TestPlaceToken_RefusesWhatItCouldNotSeedFromTheRightAccount(t *testing.T) {
	p, root := accountsProvider(t)
	require.NoError(t, os.Symlink(filepath.Join(root, "login", LoginTokenFile), filepath.Join(p.cfg.ClaudeAccounts, "linked-token")))
	require.NoError(t, os.Mkdir(filepath.Join(p.cfg.ClaudeAccounts, "linked"), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(root, "login", LoginTokenFile), filepath.Join(p.cfg.ClaudeAccounts, "linked", LoginTokenFile)))
	require.NoError(t, os.Mkdir(filepath.Join(p.cfg.ClaudeAccounts, "empty"), 0o700))

	for name, id := range map[string]string{
		"an unknown account":       "nobody",
		"a path":                   "../login",
		"a name with a dot":        "a.b",
		"an account with no token": "empty",
		"a token that is a link":   "linked",
	} {
		assert.Error(t, p.placeToken("ws", id, true), name)
	}
	_, err := os.Lstat(filepath.Join(p.tokenFolder("ws"), LoginTokenFile))
	assert.ErrorIs(t, err, os.ErrNotExist, "no other account's token is left in its place")
}

func TestPlaceToken_ASwitchDoesNotMakeTheFolderOfADeletedWorkspace(t *testing.T) {
	p, _ := accountsProvider(t)

	err := p.placeToken("gone", "second", false)

	assert.ErrorIs(t, err, errWorkspaceGone)
	_, statErr := os.Lstat(p.tokenFolder("gone"))
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestDropToken_RemovesTheFolderWithTheToken(t *testing.T) {
	p, _ := accountsProvider(t)
	require.NoError(t, p.placeToken("ws", "", true))

	require.NoError(t, p.dropToken("ws"))

	_, err := os.Lstat(p.tokenFolder("ws"))
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.NoError(t, p.dropToken("ws"), "a folder already gone is no error")
}

func TestStaleLogin_ASwitchBetweenTheWholeFolderAndATokenFolderIsStale(t *testing.T) {
	p, _ := accountsProvider(t)
	whole := loginProvider(t, p.cfg.LoginDir, spec().Image)

	assert.True(t, p.staleLogin(map[string]string{labelLogin: p.cfg.LoginDir}), "made with the whole folder, the place now gives a token folder")
	assert.False(t, p.staleLogin(map[string]string{labelLogin: p.cfg.LoginDir, labelToken: "true"}))
	assert.True(t, whole.staleLogin(map[string]string{labelLogin: p.cfg.LoginDir, labelToken: "true"}), "made with a token folder, the place now gives the whole folder")
	assert.False(t, p.staleLogin(map[string]string{}), "a container with no login is the login's business no more than before")
}

// engineLists answers an engine's container list with the containers given, and fails any other call.
func engineLists(t *testing.T, items []map[string]any) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			assert.Contains(t, r.URL.Query().Get("filters"), "bot.garam.sh/bot-name=bot-a", "only the Bot's containers are asked for")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(items)

			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	return "tcp://" + strings.TrimPrefix(srv.URL, "http://")
}

func TestSwitchAccount_ReplacesTheTokenOfEachWorkspaceOfTheBotAndCountsTheRunningOnes(t *testing.T) {
	p, _ := accountsProvider(t)
	labels := func(name string) map[string]string {
		return map[string]string{labelPlace: "test", labelWorkspace: name, labelBotName: "bot-a", labelToken: "true", labelLogin: p.cfg.LoginDir}
	}
	for _, name := range []string{"one", "two", "kept", "whole", "foreign"} {
		require.NoError(t, p.placeToken(v1alpha1.Name(name), "", true))
	}
	p.cfg.Host = engineLists(t, []map[string]any{
		{"Id": "1", "State": "running", "Labels": labels("one")},
		{"Id": "2", "State": "exited", "Labels": labels("two")},
		{"Id": "3", "State": "running", "Labels": map[string]string{labelPlace: "test", labelWorkspace: "whole", labelBotName: "bot-a", labelLogin: p.cfg.LoginDir}},
		{"Id": "4", "State": "running", "Labels": labels("deleted")},
		{"Id": "5", "State": "running", "Labels": map[string]string{labelPlace: "other", labelWorkspace: "foreign", labelBotName: "bot-a", labelToken: "true"}},
		{"Id": "6", "State": "running", "Labels": map[string]string{labelPlace: "test", labelWorkspace: "foreign", labelBotName: "bot-b", labelToken: "true"}},
		{"Id": "7", "State": "running", "Labels": map[string]string{labelPlace: "test", labelWorkspace: "../../login", labelBotName: "bot-a", labelToken: "true"}},
	})
	engine, err := New(p.cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })

	n, err := engine.SwitchAccount(t.Context(), "bot-a", "second")

	require.NoError(t, err)
	assert.Equal(t, 1, n, "one running workspace with a token folder; a stopped one is changed and not counted, one with the whole folder has none, one deleted is skipped")
	for name, want := range map[string]string{"one": "second-token", "two": "second-token", "kept": "first-token", "whole": "first-token", "foreign": "first-token"} {
		got, err := os.ReadFile(filepath.Join(engine.tokenFolder(v1alpha1.Name(name)), LoginTokenFile))
		require.NoError(t, err, name)
		assert.Equal(t, want, string(got), name)
	}
	_, err = os.Lstat(engine.tokenFolder("deleted"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestSwitchAccount_ChangesNothingWhereThePlaceKeepsNoAccounts(t *testing.T) {
	n, err := loginProvider(t, "/var/lib/login", spec().Image).SwitchAccount(t.Context(), "bot-a", "second")

	assert.NoError(t, err)
	assert.Zero(t, n)
}

func TestSwitchAccount_ASourceTokenThatIsMissingIsAnErrorNotAMissingWorkspace(t *testing.T) {
	p, _ := accountsProvider(t)
	require.NoError(t, os.Mkdir(filepath.Join(p.cfg.ClaudeAccounts, "empty"), 0o700))
	require.NoError(t, p.placeToken("one", "", true))
	p.cfg.Host = engineLists(t, []map[string]any{
		{"Id": "1", "State": "running", "Labels": map[string]string{labelPlace: "test", labelWorkspace: "one", labelBotName: "bot-a", labelToken: "true"}},
	})
	engine, err := New(p.cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })

	n, err := engine.SwitchAccount(t.Context(), "bot-a", "empty")

	require.Error(t, err, "the account has no token")
	assert.NotErrorIs(t, err, errWorkspaceGone)
	assert.Zero(t, n)
	got, err := os.ReadFile(filepath.Join(engine.tokenFolder("one"), LoginTokenFile))
	require.NoError(t, err)
	assert.Equal(t, "first-token", string(got), "the workspace keeps the token it had")

	// Control: the same switch to an account that has a token succeeds.
	n, err = engine.SwitchAccount(t.Context(), "bot-a", "second")
	require.NoError(t, err)
	assert.Equal(t, 1, n)
}

func TestSwitchAccount_ADefaultAccountWithNoTokenIsAnError(t *testing.T) {
	p, root := accountsProvider(t)
	require.NoError(t, p.placeToken("one", "second", true))
	require.NoError(t, os.Remove(filepath.Join(root, "login", LoginTokenFile)))
	p.cfg.Host = engineLists(t, []map[string]any{
		{"Id": "1", "State": "running", "Labels": map[string]string{labelPlace: "test", labelWorkspace: "one", labelBotName: "bot-a", labelToken: "true"}},
	})
	engine, err := New(p.cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })

	_, err = engine.SwitchAccount(t.Context(), "bot-a", "default")

	assert.Error(t, err)
	assert.NotErrorIs(t, err, errWorkspaceGone)
}

func TestPlaceToken_TightensTheParentsAndRefusesOneThatIsALink(t *testing.T) {
	p, root := accountsProvider(t)
	require.NoError(t, os.MkdirAll(filepath.Join(p.cfg.TokenDir, "test"), 0o777))
	require.NoError(t, os.Chmod(p.cfg.TokenDir, 0o777))
	require.NoError(t, os.Chmod(filepath.Join(p.cfg.TokenDir, "test"), 0o777))

	require.NoError(t, p.placeToken("ws", "", true))

	for _, dir := range []string{p.cfg.TokenDir, filepath.Join(p.cfg.TokenDir, "test")} {
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm(), dir)
	}

	// Control above: a real folder is accepted. A link in its place is not followed.
	require.NoError(t, os.RemoveAll(p.cfg.TokenDir))
	require.NoError(t, os.Mkdir(filepath.Join(root, "elsewhere"), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(root, "elsewhere"), p.cfg.TokenDir))
	assert.Error(t, p.placeToken("ws", "", true))
	entries, err := os.ReadDir(filepath.Join(root, "elsewhere"))
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestPlaceToken_ALeftoverStagedFileIsReplacedAndNotLeft(t *testing.T) {
	p, _ := accountsProvider(t)
	require.NoError(t, p.placeToken("ws", "", true))
	staged := filepath.Join(p.tokenFolder("ws"), LoginTokenFile+stagedSuffix)
	require.NoError(t, os.WriteFile(staged, []byte("stale"), 0o600))

	require.NoError(t, p.placeToken("ws", "second", false))

	_, err := os.Lstat(staged)
	assert.ErrorIs(t, err, os.ErrNotExist)
	got, err := os.ReadFile(filepath.Join(p.tokenFolder("ws"), LoginTokenFile))
	require.NoError(t, err)
	assert.Equal(t, "second-token", string(got))
}
