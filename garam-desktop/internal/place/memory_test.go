package place_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"

	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveMemory serves the reference daemon, which holds no home, with
// this account as the place's owner (MEM-4).
func serveMemory(t *testing.T) *reference.Server {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	server := &http.Server{Handler: daemon.Handler(), ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return daemon
}

func TestMemory_ABotWithNoHomeIsRefusedForRead_Edit_AndForget(t *testing.T) {
	daemon := serveMemory(t)
	addBot(t, daemon, "mira", "Game Lead")
	client := place.New(nil)
	edit := v1alpha1.MemoryEdit{File: v1alpha1.MemoryIndex, Line: 1, Was: "- one", Text: "- 1"}

	_, err := client.Memory(t.Context(), "mira", v1alpha1.MemoryIndex)
	require.ErrorIs(t, err, place.ErrNoHome)
	_, err = client.Memory(t.Context(), "mira", "travel.md")
	require.ErrorIs(t, err, place.ErrNoHome)
	require.ErrorIs(t, client.EditMemory(t.Context(), "mira", edit), place.ErrNoHome)
	require.ErrorIs(t, client.ForgetMemory(t.Context(), "mira", edit), place.ErrNoHome)
}

func TestMemory_ABotThePlaceDoesNotHoldIsNotFound(t *testing.T) {
	serveMemory(t)

	_, err := place.New(nil).Memory(t.Context(), "nobody", v1alpha1.MemoryIndex)

	require.ErrorIs(t, err, place.ErrNotFound)
}

func TestMemory_ARequestTheDaemonWillNeverAdmitIsInvalid(t *testing.T) {
	daemon := serveMemory(t)
	addBot(t, daemon, "mira", "Game Lead")
	client := place.New(nil)

	_, err := client.Memory(t.Context(), "mira", "notes.txt")
	require.ErrorIs(t, err, place.ErrInvalid)
	err = client.EditMemory(t.Context(), "mira", v1alpha1.MemoryEdit{File: v1alpha1.MemoryIndex, Line: 0, Was: "a", Text: "b"})
	require.ErrorIs(t, err, place.ErrInvalid)
	err = client.EditMemory(t.Context(), "mira", v1alpha1.MemoryEdit{File: v1alpha1.MemoryIndex, Line: 1, Was: "a"})
	require.ErrorIs(t, err, place.ErrInvalid, "an edit with no text is not a forget")
}

func TestMemory_ForgetIgnoresTheTextItIsGiven(t *testing.T) {
	daemon := serveMemory(t)
	addBot(t, daemon, "mira", "Game Lead")

	err := place.New(nil).ForgetMemory(t.Context(), "mira",
		v1alpha1.MemoryEdit{File: v1alpha1.MemoryIndex, Line: 1, Was: "a", Text: "ignored"})

	require.ErrorIs(t, err, place.ErrNoHome, "the request was a valid forget, so the daemon reached the Bot's home")
	assert.NotErrorIs(t, err, place.ErrInvalid)
}
