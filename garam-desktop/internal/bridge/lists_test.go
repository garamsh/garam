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
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, []byte(`{"networks":[]}`)))
	require.NoError(t, b.Put(t.Context(), "models-listed", nil))

	got, err := os.ReadFile(filepath.Join(gateway, hosts))
	require.NoError(t, err)
	assert.Len(t, got, 1<<17)
	assert.Equal(t, []string{bridge.PCAddresses}, names(t, told))
	assert.Equal(t, []string{"models-listed", hosts}, names(t, gateway), "nothing is left beside them")

	require.NoError(t, b.Remove(t.Context(), hosts))
	require.NoError(t, b.Remove(t.Context(), hosts), "one that is not there")
	assert.Equal(t, []string{"models-listed"}, names(t, gateway))
}

// networks is what the PC tells of its addresses in so many bytes.
func networks(size int) []byte {
	const around = `{"networks":[""]}`
	return []byte(`{"networks":["` + strings.Repeat("1", size-len(around)) + `"]}`)
}

func TestFiles_TakesNoOtherNameAndNoLargerList(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(told, gateway)})
	id := egresssocket.ID("ada")
	for _, name := range []string{"", "..", "../" + id + ".hosts", id, id + ".proxy", id + ".hosts/x", id + ".llm.new", "control", "token-broker", "pc-memory.new", "/etc/passwd", id + ".hosts\n", strings.ToUpper(id) + ".hosts"} {
		require.Error(t, b.Put(t.Context(), name, []byte("x")), name)
		require.Error(t, b.Remove(t.Context(), name), name)
	}
	require.Error(t, b.Put(t.Context(), id+".hosts", make([]byte, 1<<17+1)))
	require.Error(t, b.Put(t.Context(), bridge.PCAddresses, networks(1<<16+1)))
	require.Error(t, b.Put(t.Context(), bridge.PCAddresses, networks(1<<16)), "with how long it holds it is too long for its readers")
	assert.Empty(t, names(t, gateway))
	assert.Empty(t, names(t, told))
	require.NoError(t, b.Put(t.Context(), bridge.PCAddresses, networks(1<<16-100)), "the control")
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
	models := egresssocket.ID("ada") + ".models"
	require.NoError(t, b.Put(t.Context(), models, []byte("whole")))
	require.NoError(t, take(t, over, "the end of a list"))
	c, err := b.Dial(t.Context(), bridge.Lists)
	require.NoError(t, err)
	_, err = io.WriteString(c, models+"\n9 100\ncut")
	require.NoError(t, err)
	require.NoError(t, c.Close())
	require.Error(t, take(t, over, "the end of a list that is cut"))
	got, err := os.ReadFile(filepath.Join(gateway, models))
	require.NoError(t, err)
	assert.Equal(t, "whole", string(got))
}

// A list that was given up may arrive after the next of its name: it is
// dropped, also where the next removed it.
func TestFiles_DropsAListThatComesAfterALaterOne(t *testing.T) {
	told, gateway := t.TempDir(), t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(told, gateway)})
	say := func(name, rest string) string {
		c, err := b.Dial(t.Context(), bridge.Lists)
		require.NoError(t, err)
		defer func() { _ = c.Close() }()
		answer := make([]byte, 1)
		for _, words := range []string{name + "\n", rest} {
			_, err = io.WriteString(c, words)
			require.NoError(t, err)
			_, err = io.ReadFull(c, answer)
			require.NoError(t, err)
		}
		return string(answer)
	}
	assert.Equal(t, "+", say("models-listed", "5 3\nnew"))
	assert.Equal(t, "-", say("models-listed", "4 3\nold"))
	assert.Equal(t, "-", say("models-listed", "5 3\nold"))
	got, err := os.ReadFile(filepath.Join(gateway, "models-listed"))
	require.NoError(t, err)
	assert.Equal(t, "new", string(got))
	assert.Equal(t, "+", say("models-listed", "7 -1\n"))
	assert.Equal(t, "-", say("models-listed", "6 3\nold"))
	assert.Equal(t, "+", say(bridge.PCAddresses, "1 15\n{\"networks\":[]}"), "each name has its own numbers")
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

// An errand's workspace reaches the LLM socket of its bot's by a link,
// which takes no socket's place and names nothing but a workspace.
func TestFiles_LinksAWorkspaceToAnothers(t *testing.T) {
	gateway := t.TempDir()
	pc, linux := pipes(t)
	b, _ := join(t, pc, linux, nil, map[string]bridge.Target{bridge.Lists: bridge.Files(t.TempDir(), gateway)})
	ada, bo, errand := egresssocket.ID("ada"), egresssocket.ID("bo"), egresssocket.ID("errand")
	at := filepath.Join(gateway, errand+".llm")
	for _, id := range []string{ada, bo} {
		require.NoError(t, b.Put(t.Context(), errand+".llm", []byte(id)))
		to, err := os.Readlink(at)
		require.NoError(t, err)
		assert.Equal(t, id+".llm", to)
	}
	for _, id := range []string{"", ada + ".llm", "../" + ada, "/run/x", ada + "\n"} {
		require.Error(t, b.Put(t.Context(), errand+".llm", []byte(id)), id)
	}
	assert.Equal(t, []string{errand + ".llm"}, names(t, gateway))
	require.NoError(t, b.Remove(t.Context(), errand+".llm"))
	require.NoError(t, b.Remove(t.Context(), errand+".llm"), "one that is not there")
	assert.Empty(t, names(t, gateway))

	l, err := net.Listen("unix", filepath.Join(gateway, bo+".llm"))
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	require.Error(t, b.Put(t.Context(), bo+".llm", []byte(ada)))
	require.NoError(t, b.Remove(t.Context(), bo+".llm"))
	assert.Equal(t, []string{bo + ".llm"}, names(t, gateway), "the gateway's socket stays")
}
