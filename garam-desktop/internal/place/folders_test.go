package place_test

import (
	"context"
	"errors"
	"io"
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

// keeping is the reference daemon with folders of its own to answer for,
// which the reference keeps none of: asked are the removals it was asked
// for, and noTrash refuses one that is not for good.
type keeping struct {
	asked   []string
	noTrash bool
	broken  bool
}

func serveKeeping(t *testing.T) *keeping {
	t.Helper()
	dir, err := os.MkdirTemp("", "place-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := v1alpha1.Listen(socket, -1)
	require.NoError(t, err)
	daemon := reference.New(reference.Options{Admitted: []int{os.Getuid()}, Owners: []int{os.Getuid()}})
	k := &keeping{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || filepath.Base(r.URL.Path) != "remove" {
			daemon.Handler().ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		k.asked = append(k.asked, r.URL.Path+" "+string(body))
		if k.broken {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"` + v1alpha1.ErrTemporarilyUnavailable + `","message":"the disk failed"}`))
			return
		}
		if k.noTrash && string(body) == `{}` {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"` + v1alpha1.ErrTrashUnavailable + `","message":"no trash"}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := &http.Server{Handler: handler, ConnContext: v1alpha1.ConnContext}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	t.Setenv(v1alpha1.SocketEnv, socket)
	return k
}

func TestDeleteAfterTask_RemovesTheFoldersAsAskedBeforeTheBot(t *testing.T) {
	daemon := serveKeeping(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	outcome, err := client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{Conversations: true}, nil)

	require.NoError(t, err)
	assert.Equal(t, place.Deleted, outcome)
	assert.Equal(t, []string{`/daemon/v1alpha1/objects/Bot/mira/folders/remove {"conversations":true}`}, daemon.asked)
}

func TestDeleteAfterTask_KeepsTheBotWhereThereIsNoTrash(t *testing.T) {
	daemon := serveKeeping(t)
	daemon.noTrash = true
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	_, err = client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)

	require.ErrorIs(t, err, place.ErrTrashUnavailable)
	_, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err, "a bot whose folders stayed is not deleted")

	outcome, err := client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{Permanent: true}, nil)

	require.NoError(t, err)
	assert.Equal(t, place.Deleted, outcome)
}

func TestDeleteNow_LeavesTheFolders(t *testing.T) {
	daemon := serveKeeping(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	require.NoError(t, client.DeleteNow(t.Context(), "mira"))

	assert.Empty(t, daemon.asked, "nobody was asked about them")
}

func TestDeleteErrandBot_RemovesItsFoldersForGood(t *testing.T) {
	daemon := serveKeeping(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	require.NoError(t, client.DeclareErrand(t.Context(), "errand-1", "mira", "a soul", "instructions", ""))

	require.ErrorIs(t, client.DeleteErrandBot(t.Context(), "mira"), place.ErrOwnerConflict)
	require.NoError(t, client.DeleteErrandBot(t.Context(), "errand-1"))

	assert.Equal(t, []string{`/daemon/v1alpha1/objects/Bot/errand-1/folders/remove {"permanent":true,"conversations":true}`},
		daemon.asked)
	_, err = client.Describe(t.Context(), "errand-1")
	require.ErrorIs(t, err, place.ErrNotFound)
	require.NoError(t, client.DeleteErrandBot(t.Context(), "errand-1"), "one that is gone is removed")
}

func TestDeleteAfterTask_KeepsTheBotWhereTheMoveFails(t *testing.T) {
	daemon := serveKeeping(t)
	daemon.broken = true
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	_, err = client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, nil)

	require.ErrorIs(t, err, place.ErrFoldersKept)
	_, err = client.Describe(t.Context(), "mira")
	require.NoError(t, err)
}

func TestCheckRemoval_StopsNothing(t *testing.T) {
	serveKeeping(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	require.NoError(t, client.CheckRemoval(t.Context(), "mira", false))

	bot, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.False(t, bot.Stopped || bot.Stopping)
}

func TestDeleteAfterTask_EndsTheChatAfterTheFoldersAndBeforeTheBot(t *testing.T) {
	daemon := serveKeeping(t)
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)
	failing := func(ctx context.Context) error {
		assert.Len(t, daemon.asked, 1, "the folders went first")
		_, err := client.Describe(ctx, "mira")
		assert.NoError(t, err, "the bot is still there")
		return errors.New("no")
	}

	_, err = client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, failing)

	var step *place.StepError
	require.ErrorAs(t, err, &step)
	assert.Equal(t, place.StepChat, step.Step)
	bot, err := client.Describe(t.Context(), "mira")
	require.NoError(t, err)
	assert.True(t, bot.Stopped)
}

func TestDeleteAfterTask_LeavesTheChatWhereTheFoldersStayed(t *testing.T) {
	daemon := serveKeeping(t)
	daemon.broken = true
	client := place.New(nil)
	_, err := client.CreateBot(t.Context(), "mira", settings("Game Lead"))
	require.NoError(t, err)

	_, err = client.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{}, func(context.Context) error {
		t.Error("the chat was touched")
		return nil
	})

	var step *place.StepError
	require.ErrorAs(t, err, &step)
	assert.Equal(t, place.StepFolders, step.Step)
}
