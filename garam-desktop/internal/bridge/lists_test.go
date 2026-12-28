package bridge_test

import (
	"context"
	"io"
	"net"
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
	require.Error(t, b.Put(t.Context(), bridge.PCAddresses, make([]byte, 1<<16+1)))
	assert.Empty(t, names(t, gateway))
	assert.Empty(t, names(t, told))
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, make([]byte, 1<<16)), "the control")
	require.NoError(t, b.Put(t.Context(), id+".hosts", []byte("x")), "the control")
}

// A list that is cut leaves the one before.
func TestFiles_KeepsTheListBeforeOneThatIsCut(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	over, files := make(chan error, 2), bridge.Files(told, gateway)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: func(ctx context.Context, c net.Conn) error {
		err := files(ctx, c)
		over <- err
		return err
	}})
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, []byte("whole")))
	require.NoError(t, take(t, over, "the end of a list"))
	c, err := b.Dial(t.Context(), bridge.Lists)
	require.NoError(t, err)
	_, err = io.WriteString(c, bridge.PCAddresses+" 100 9\ncut")
	require.NoError(t, err)
	require.NoError(t, c.Close())
	require.Error(t, take(t, over, "the end of a list that is cut"))
	got, err := os.ReadFile(filepath.Join(told, bridge.PCAddresses))
	require.NoError(t, err)
	assert.Equal(t, "whole", string(got))
}

// A list that was given up may arrive after the next of its name: it is
// dropped, also where the next removed it.
func TestFiles_DropsAListThatComesAfterALaterOne(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(told, gateway)})
	say := func(line string) string {
		c, err := b.Dial(t.Context(), bridge.Lists)
		require.NoError(t, err)
		defer func() { _ = c.Close() }()
		_, err = io.WriteString(c, line)
		require.NoError(t, err)
		answer := make([]byte, 1)
		_, err = io.ReadFull(c, answer)
		require.NoError(t, err)
		return string(answer)
	}
	assert.Equal(t, "+", say("models-listed 3 5\nnew"))
	assert.Equal(t, "-", say("models-listed 3 4\nold"))
	assert.Equal(t, "-", say("models-listed 3 5\nold"))
	got, err := os.ReadFile(filepath.Join(gateway, "models-listed"))
	require.NoError(t, err)
	assert.Equal(t, "new", string(got))
	assert.Equal(t, "+", say("models-listed -1 7\n"))
	assert.Equal(t, "-", say("models-listed 3 6\nold"))
	assert.Equal(t, "+", say(bridge.PCAddresses+" 3 1\nown"), "each name has its own numbers")
	assert.Empty(t, names(t, gateway))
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
