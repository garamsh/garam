// Package boundary holds the test that keeps the two paths of the app
// apart (ADR-0202 decision 3): the PC's own place and the whole
// account share no code, so a token of one can never reach the other.
package boundary_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	place    = "github.com/garamsh/garam/garam-desktop/internal/place"
	account  = "github.com/garamsh/garam/garam-desktop/internal/account"
	tasktool = "github.com/garamsh/garam/bot/api/tasktool"
	hubtool  = "github.com/garamsh/garam/bot/api/hubtool"
	// secretform is the rule of what has a secret's form, which hubtool
	// holds a work's name to before it leaves the PC (bot ADR 0117
	// decision 9).
	secretform = "github.com/garamsh/garam/bot/api/secretform"
)

// shared are the packages of bot either path and the hub may use: they
// hold nothing to share a token through (ADR-0381, ADR-0389).
var shared = []string{tasktool, hubtool, secretform}

// read opens every source file of the package in dir, which the test
// cache tracks: go list's answer is not an input it sees, and a new
// import between two packages already linked changes no binary.
func read(t *testing.T, dir string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", dir, "*.go"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, f := range files {
		_, err := os.ReadFile(f)
		require.NoError(t, err)
	}
}

// deps lists the packages pkg depends on, itself included.
func deps(t *testing.T, pkg string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).Output()
	require.NoError(t, err)
	return strings.Fields(string(out))
}

// has reports whether any of deps but those of shared is prefix or lies
// under it.
func has(deps []string, prefix string) (string, bool) {
	for _, d := range deps {
		if slices.Contains(shared, d) {
			continue
		}
		if d == prefix || strings.HasPrefix(d, prefix+"/") {
			return d, true
		}
	}
	return "", false
}

func TestPaths_ShareNoCode(t *testing.T) {
	for _, c := range []struct {
		pkg       string
		forbidden []string
	}{
		{account, []string{place, "github.com/garamsh/garam/bot"}},
		{place, []string{account, "github.com/garamsh/garam/lib/session", "github.com/garamsh/garam/lib/platform-sdk-go"}},
	} {
		read(t, filepath.Base(c.pkg))
		got := deps(t, c.pkg)
		for _, f := range c.forbidden {
			if d, found := has(got, f); found {
				t.Errorf("%s depends on %s, which the two paths must not share (ADR-0202)", c.pkg, d)
			}
		}
	}
}

// TestSharedTools_UseTheStandardLibraryAlone holds why the boundaries
// may let them through: no token, connection or type of the daemon can
// come with them (ADR-0381).
func TestSharedTools_UseTheStandardLibraryAlone(t *testing.T) {
	for pkg, uses := range map[string][]string{
		tasktool: {tasktool}, secretform: {secretform}, hubtool: {secretform, tasktool, hubtool},
	} {
		read(t, filepath.Join("..", "..", "bot", "api", filepath.Base(pkg)))
		out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", pkg).Output()
		require.NoError(t, err)
		require.Equal(t, uses, strings.Fields(string(out)))
	}
}

func TestHas_LetsTheSharedToolsThroughAndNothingBesideThem(t *testing.T) {
	const root = "github.com/garamsh/garam/bot"
	_, found := has(shared, root)
	require.False(t, found)
	for _, d := range []string{root, root + "/api", tasktool + "/more", tasktool + "s", hubtool + "/more"} {
		_, found := has([]string{tasktool, d}, root)
		require.True(t, found, d)
	}
}
