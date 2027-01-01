package hostworkspace

import (
	"bytes"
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

// The sandbox that removes opencode's sessions runs the same program a
// workspace does: on a PC with opencode in the home alone, that file, read-only
// and with nothing beside it.
func TestProvider_RemovesWithThePersonsOwnOpencodeWhereTheSystemHoldsNone(t *testing.T) {
	requireSandbox(t)
	p := newTestProvider(t, testConfig(t))
	// Not below /tmp, which the sandbox has its own of.
	home, err := os.MkdirTemp("/var/tmp", "hw-home-")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(home)) })
	// A shell stands in for opencode: a program by itself that says what it sees.
	shell, err := os.ReadFile("/bin/sh")
	require.NoError(t, err)
	own := filepath.Join(home, ".opencode", "bin", "opencode")
	require.NoError(t, os.MkdirAll(filepath.Dir(own), 0o700))
	require.NoError(t, os.WriteFile(own, shell, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".opencode", "auth.json"), []byte("{}"), 0o600))
	p.cfg.OpencodeCommand, p.commandPath = own, t.TempDir()
	l := p.layout("w", false)
	store := openCodeStore{root: l.data, under: ".home/.local/share/opencode"}
	require.NoError(t, os.MkdirAll(store.host(), 0o700))
	engine, err := p.openCode(t.Context(), l, store, t.TempDir())
	require.NoError(t, err)

	var out bytes.Buffer
	script := `command -v opencode; echo /.garam/engine/*; (: >>/.garam/engine/opencode) 2>/dev/null || echo read-only
[ -e ` + home + ` ] || echo hidden`
	code, said, err := engine.run(t.Context(), append(engine.program, "-c", script), &out)

	require.NoError(t, err)
	require.Equal(t, 0, code, string(said))
	assert.Equal(t, "/.garam/engine/opencode\n/.garam/engine/opencode\nread-only\nhidden\n", out.String())
}
