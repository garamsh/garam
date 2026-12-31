package hostworkspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// twoPlaces are the provider of a place and the one beside it with no network, as the daemon links them.
func twoPlaces(t *testing.T) (public, isolated *Provider) {
	t.Helper()
	cfg := testConfig(t)
	public = newTestProvider(t, cfg)
	cfg.Place += "-isolated"

	return public, newTestProvider(t, cfg)
}

// workedIn is a stopped workspace whose Bot last wrote file at when.
func workedIn(t *testing.T, p *Provider, name v1alpha1.Name, file string, when time.Time) {
	t.Helper()
	path := filepath.Join(p.cfg.dir(name), file)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(string(name)), 0o600))
	require.NoError(t, os.Chtimes(path, when, when))
	require.NoError(t, p.cfg.save(name, record{}))
}

// atFile is what the workspace's folder has at file, empty where it has none.
func atFile(t *testing.T, p *Provider, name v1alpha1.Name, file string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.cfg.dir(name), file))
	if !os.IsNotExist(err) {
		require.NoError(t, err)
	}

	return string(raw)
}

func TestTake_MovesTheFolderToTheNewNameWithItsFiles_ADR0451(t *testing.T) {
	for _, toIsolated := range []bool{true, false} {
		t.Run(map[bool]string{true: "to no network", false: "to the network"}[toIsolated], func(t *testing.T) {
			public, isolated := twoPlaces(t)
			from, to, was, name := public, isolated, v1alpha1.Name("gb-ada"), v1alpha1.Name("gi-ada")
			if !toIsolated {
				from, to, was, name = isolated, public, "gi-ada", "gb-ada"
			}
			workedIn(t, from, was, "data/work.txt", time.Now())

			kept, err := to.Take(t.Context(), from, was, name)

			require.NoError(t, err)
			assert.False(t, kept)
			assert.Equal(t, string(was), atFile(t, to, name, "data/work.txt"))
			assert.NoDirExists(t, from.cfg.dir(was))
		})
	}
}

// Out of developer mode, back into it, and out again leaves a folder at each name.
func TestTake_GivesTheFolderTheBotWorkedInLastAndKeepsTheOther_ADR0451(t *testing.T) {
	earlier, later := time.Now().Add(-time.Hour), time.Now()
	for _, c := range []struct {
		name, oldFile, newFile string
		old, held              time.Time
		want                   v1alpha1.Name
	}{
		{"the old name's is the later", "data/work.txt", "data/work.txt", later, earlier, "gb-ada"},
		{"the new name's is the later", "data/work.txt", "data/work.txt", earlier, later, "gi-ada"},
		{"a conversation counts", "engine/projects/p/s.jsonl", "data/work.txt", later, earlier, "gb-ada"},
		{"what a start writes does not", "data/work.txt", "engine/log/start", earlier, later, "gb-ada"},
	} {
		t.Run(c.name, func(t *testing.T) {
			public, isolated := twoPlaces(t)
			workedIn(t, public, "gb-ada", c.oldFile, c.old)
			workedIn(t, isolated, "gi-ada", c.newFile, c.held)
			other, otherFile := v1alpha1.Name("gi-ada"), c.newFile
			if c.want == "gi-ada" {
				other, otherFile = "gb-ada", c.oldFile
			}
			wantFile := c.oldFile
			if c.want == "gi-ada" {
				wantFile = c.newFile
			}

			kept, err := isolated.Take(t.Context(), public, "gb-ada", "gi-ada")

			require.NoError(t, err)
			assert.True(t, kept)
			assert.Equal(t, string(c.want), atFile(t, isolated, "gi-ada", wantFile), "the bot's")
			assert.Equal(t, string(other), atFile(t, public, "gb-ada", otherFile), "the kept one")
		})
	}
}

func TestTake_LeavesEachFolderWhereItWasWhenItCannotMove_ADR0451(t *testing.T) {
	public, isolated := twoPlaces(t)
	workedIn(t, public, "gb-ada", "data/work.txt", time.Now())
	// A folder with no record that is not empty is in the way of the new name.
	require.NoError(t, os.MkdirAll(filepath.Join(isolated.cfg.dir("gi-ada"), "data"), 0o700))

	_, err := isolated.Take(t.Context(), public, "gb-ada", "gi-ada")

	require.Error(t, err)
	assert.Equal(t, "gb-ada", atFile(t, public, "gb-ada", "data/work.txt"))
}
