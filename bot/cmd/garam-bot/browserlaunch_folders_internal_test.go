package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

func TestBrowserLauncher_AFolderIsItsIdentitysAndAnUnrecordedOneNobodys(t *testing.T) {
	var cfg daemonConfig
	cfg.browser.dir = t.TempDir()
	l := newBrowserLauncher(cfg)
	// One made by name, before owners were recorded.
	legacy := filepath.Join(cfg.browser.dir, "bots", digest("ada"), "downloads")
	require.NoError(t, os.MkdirAll(legacy, 0o700))
	require.NoError(t, l.Clear(t.Context(), "ada", "now"))

	folders, err := l.Folders(t.Context(), []string{"ada"})
	require.NoError(t, err)

	owners := map[string]string{}
	for _, f := range folders {
		assert.Equal(t, "ada", f.Bot)
		owners[f.UID] = string(f.Name)
	}
	assert.Equal(t, map[string]string{
		"now":                      "browser/" + digest("now"),
		"browser/" + digest("ada"): "browser/" + digest("ada"),
	}, owners)
	for _, f := range folders {
		if f.UID == "now" {
			require.NoError(t, l.RemoveFolder(t.Context(), f.Name, hostworkspace.Removal{Permanent: true}))
		}
	}
	assert.DirExists(t, legacy)
	assert.NoDirExists(t, l.own("now"))
}

// signedIn makes the browser folder an earlier release kept for the Bot name, a login in it.
func signedIn(t *testing.T, l *browserLauncher, name string) {
	t.Helper()
	profile := filepath.Join(l.own(name), "profile")
	require.NoError(t, os.MkdirAll(profile, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(profile, "Cookies"), []byte("signed in as "+name), 0o600))
}

func assertLogin(t *testing.T, l *browserLauncher, identity, name string) {
	t.Helper()
	login, err := os.ReadFile(filepath.Join(l.own(identity), "profile", "Cookies"))
	require.NoError(t, err)
	assert.Equal(t, "signed in as "+name, string(login))
}

func TestBrowserLauncher_AnEarlierReleasesFoldersAreTakenOverOnce(t *testing.T) {
	var cfg daemonConfig
	cfg.browser.dir = t.TempDir()
	l := newBrowserLauncher(cfg)
	signedIn(t, l, "ada")
	signedIn(t, l, "bea")
	signedIn(t, l, "gone")
	// A daemon that ended after it recorded the owner and before it moved the folder.
	require.NoError(t, recordOwner(l.own("bea"), "bea", "uid-b"))

	require.NoError(t, l.Adopt(map[string]string{"ada": "uid-a", "bea": "uid-b", "cy": "uid-c"}))

	assertLogin(t, l, "uid-a", "ada")
	assertLogin(t, l, "uid-b", "bea")
	assert.NoDirExists(t, l.own("ada"))
	assert.NoDirExists(t, l.own("uid-c"))
	// A deleted Bot's folder stays where it is, nobody's.
	assert.DirExists(t, l.own("gone"))
	folders, err := l.Folders(t.Context(), []string{"ada", "bea", "gone"})
	require.NoError(t, err)
	owners := map[string]string{}
	for _, f := range folders {
		owners[f.Bot] = f.UID
	}
	assert.Equal(t, map[string]string{"ada": "uid-a", "bea": "uid-b", "gone": "browser/" + digest("gone")}, owners)

	// A Bot made later under the deleted one's name is given nothing of it.
	require.NoError(t, l.Adopt(map[string]string{"gone": "uid-new"}))
	assert.DirExists(t, l.own("gone"))
	assert.NoDirExists(t, l.own("uid-new"))
}
