package hostworkspace

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvider_RemovesNothingWhereTheDiskHasNoRoomToRewrite(t *testing.T) {
	store := openCodeStore{root: t.TempDir(), under: "."}
	database, err := os.Create(filepath.Join(store.root, openCodeDatabase))
	require.NoError(t, err)
	// Sparse, so it takes no room of its own, and below the 16 TiB a file of
	// ext4 may have.
	require.NoError(t, database.Truncate(1<<43))
	require.NoError(t, database.Close())

	assert.ErrorContains(t, roomToRewrite(store, t.TempDir()), "no room")
}

// A program that is not there is told apart from one that failed.
func TestProvider_AProgramThatIsNotThereExitsAsSuch(t *testing.T) {
	root := shortDir(t)
	helper, err := os.Executable()
	require.NoError(t, err)
	p := newTestProvider(t, Config{
		StateDir: filepath.Join(root, "state"), Place: "p", RuntimeDir: filepath.Join(root, "run"),
		RunnersDir: filepath.Join(root, "runners"), Helper: helper,
		HelperArgs: []string{"sandbox-guest"}, RunnerArgs: []string{"workspace-runner"},
		Entrypoint: []string{"/bin/true"},
	})
	l := p.layout("w", false)
	require.NoError(t, os.MkdirAll(l.engine, 0o700))
	require.NoError(t, os.MkdirAll(l.data, 0o700))
	engine, err := p.openCode(t.Context(), l, openCodeStore{root: l.engine, under: ".", login: true}, t.TempDir())
	require.NoError(t, err)

	code, _, err := engine.run(t.Context(), look("no-such-program"), io.Discard)

	require.NoError(t, err)
	assert.Equal(t, exitNoProgram, code)
}
