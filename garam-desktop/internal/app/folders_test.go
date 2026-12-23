package app_test

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// serveFolders serves the reference daemon with the folders' answers
// given here, since it keeps no folder of its own: a removal that is not
// for good finds no trash, and every Bot has one folder.
func serveFolders(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "app-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case "folders":
			_, _ = w.Write([]byte(`{"folders":[{"path":"/state/mira/data","bytes":1}]}`))
		case "remove":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"` + v1alpha1.ErrTrashUnavailable + `","message":"no trash"}`))
		default:
			daemon.Handler().ServeHTTP(w, r)
		}
	})
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
}

func TestBotFolders_WithNoTrashTheDeleteAsksAgain(t *testing.T) {
	serveFolders(t)
	service := app.NewPlaceService(place.New(nil), nil, nil)
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	deleted, err := service.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{})

	require.NoError(t, err)
	assert.Equal(t, app.DeleteAnswer{TrashUnavailable: true}, deleted)
	left, err := service.RemoveLeftFolders(t.Context(), "uid-1", false)
	require.NoError(t, err)
	assert.True(t, left.TrashUnavailable)
}

func TestBotFolders_OpensTheFoldersTheDaemonNames(t *testing.T) {
	serveFolders(t)
	var opened []string
	service := app.NewPlaceService(place.New(nil), nil, func(folder string) error {
		opened = append(opened, folder)
		return nil
	})

	require.NoError(t, service.OpenBotFolders(t.Context(), "mira"))

	assert.Equal(t, []string{"/state/mira/data"}, opened)
}

func TestBotFolders_LeftOnesOfADaemonThatIsNotThereAreNone(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))

	left, err := app.NewPlaceService(place.New(nil), nil, nil).LeftFolders(t.Context())

	require.NoError(t, err)
	assert.Empty(t, left)
}
