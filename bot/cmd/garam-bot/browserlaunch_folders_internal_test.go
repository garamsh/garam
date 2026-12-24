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
