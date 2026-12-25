package daemon

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agent "github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bot"
)

// garam's launcher copies the place's state and its message records as hard links before a new version's first
// start, and puts the copy back when the version fails (garam ADR-0395): a file written in its place would
// change the copy as well.
func TestService_WritesIntoNoFileOfItsStateThatIsThere(t *testing.T) {
	l := newLasting(t, "example.com")
	require.NoError(t, l.begins("first"))
	state, copied := l.svc.(*service).opts.StateDir, t.TempDir()
	held := map[string]string{}
	link := func(path string) {
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		name, err := filepath.Rel(state, path)
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(copied, name)), 0o700))
		require.NoError(t, os.Link(path, filepath.Join(copied, name)))
		held[name] = string(content)
	}
	link(filepath.Join(state, stateFile))
	require.NoError(t, filepath.WalkDir(MessagesDir(state), func(path string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			link(path)
		}
		return err
	}))
	require.Greater(t, len(held), 1, "it holds a record of a message")

	putBotWithEgressHosts(t, l.svc, "other.example")
	records := bot.NewMessageRecords(filepath.Join(MessagesDir(state), "ada"))
	require.NoError(t, records.Finish("first", agent.OutcomeCompleted, "", time.Now()))
	require.NoError(t, records.Create("second", time.Now()))

	changed := 0
	for name, content := range held {
		now, err := os.ReadFile(filepath.Join(copied, name))
		require.NoError(t, err)
		assert.Equal(t, content, string(now), name)
		if own, err := os.ReadFile(filepath.Join(state, name)); err != nil || string(own) != content {
			changed++
		}
	}
	assert.GreaterOrEqual(t, changed, 2, "control: the state and the record changed since")
}
