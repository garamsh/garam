package boundary_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	internal = "github.com/garamsh/garam/garam-desktop/internal"
	wails    = "github.com/wailsapp/wails"
	bot      = "github.com/garamsh/garam/bot"
)

// hub is the hub's packages (ADR-0219 decision 1), each with those below
// it.
var hub = []string{
	"participant", "permission", "message", "product", "document",
	"automation", "connectors", "bottool", "organization", "store", "errand",
	"personaltask", "worktask", "inbox", "worker",
}

// hubPackages lists the directories under internal that hold a hub
// package.
func hubPackages(t *testing.T) []string {
	t.Helper()
	var dirs []string
	for _, root := range hub {
		if _, err := os.Stat(filepath.Join("..", root)); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(filepath.Join("..", root), func(path string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			dir, err := filepath.Rel("..", filepath.Dir(path))
			if !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
			return err
		})
		require.NoError(t, err)
	}
	require.NotEmpty(t, dirs)
	return dirs
}

// A domain package holds no type of Wails or of the daemon, only a
// <domain>/daemon/ package reaches place, and no hub package reaches
// account (ADR-0219 decision 2).
func TestHub_ImportRules(t *testing.T) {
	for _, dir := range hubPackages(t) {
		forbidden := []string{account, wails}
		if filepath.Base(dir) != "daemon" {
			forbidden = append(forbidden, place, bot)
		}
		read(t, dir)
		got := deps(t, internal+"/"+filepath.ToSlash(dir))
		for _, f := range forbidden {
			if d, found := has(got, f); found {
				t.Errorf("%s depends on %s, which it must not (ADR-0219)", dir, d)
			}
		}
	}
}
