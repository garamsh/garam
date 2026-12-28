package bridge_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/egresssocket"
	"github.com/garamsh/garam/garam-desktop/internal/bridge"
)

func TestFiles_PutsEachListWholeInItsOwnFolder(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(told, gateway)})
	hosts := egresssocket.ID("ada") + ".hosts"
	require.NoError(t, b.Put(t.Context(), hosts, []byte("one")))
	require.NoError(t, b.Put(t.Context(), hosts, []byte(strings.Repeat("2", 1<<17))))
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, []byte("{}")))
	require.NoError(t, b.Put(t.Context(), "models-listed", nil))

	got, err := os.ReadFile(filepath.Join(gateway, hosts))
	require.NoError(t, err)
	assert.Len(t, got, 1<<17)
	got, err = os.ReadFile(filepath.Join(told, bridge.PCAddresses))
	require.NoError(t, err)
	assert.Equal(t, "{}", string(got))
	assert.Equal(t, []string{"models-listed", hosts}, names(t, gateway), "nothing is left beside them")

	require.NoError(t, b.Remove(t.Context(), hosts))
	require.NoError(t, b.Remove(t.Context(), hosts), "one that is not there")
	assert.Equal(t, []string{"models-listed"}, names(t, gateway))
}

func TestFiles_TakesNoOtherNameAndNoLargerList(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(told, gateway)})
	id := egresssocket.ID("ada")
	for _, name := range []string{"", "..", "../" + id + ".hosts", id, id + ".proxy", id + ".hosts/x", "control", "/etc/passwd", id + ".hosts\n", strings.ToUpper(id) + ".hosts"} {
		require.Error(t, b.Put(t.Context(), name, []byte("x")), name)
		require.Error(t, b.Remove(t.Context(), name), name)
	}
	require.Error(t, b.Put(t.Context(), id+".hosts", make([]byte, 1<<17+1)))
	assert.Empty(t, names(t, gateway))
	assert.Empty(t, names(t, told))
	require.NoError(t, b.Put(t.Context(), id+".hosts", []byte("x")), "the control")
}

// A list that is cut leaves the one before.
func TestFiles_KeepsTheListBeforeOneThatIsCut(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(told, gateway)})
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, []byte("whole")))
	c, err := b.Dial(t.Context(), bridge.Lists)
	require.NoError(t, err)
	_, err = io.WriteString(c, bridge.PCAddresses+" 100\ncut")
	require.NoError(t, err)
	require.NoError(t, c.(interface{ CloseWrite() error }).CloseWrite())
	answer, _ := io.ReadAll(c)
	assert.Equal(t, "-", string(answer))
	got, err := os.ReadFile(filepath.Join(told, bridge.PCAddresses))
	require.NoError(t, err)
	assert.Equal(t, "whole", string(got))
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var all []string
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all
}
