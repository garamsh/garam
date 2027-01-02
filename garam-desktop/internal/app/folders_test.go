package app_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/api/daemon/v1alpha1/reference"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/stopped"
	stoppedsqlite "github.com/garamsh/garam/garam-desktop/internal/stopped/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

// serveFolders serves the reference daemon with the folders' answers
// given here, since it keeps no folder of its own: a removal that is not
// for good finds no trash, and every Bot has one folder.
func serveFolders(t *testing.T) { serveFolderDaemon(t, true, v1alpha1.ErrTrashUnavailable) }

// serveFolderDaemon is serveFolders, or without noTrash a daemon whose folders go.
func serveFolderDaemon(t *testing.T, noTrash bool, refused string) {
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
		case "check":
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"error":"` + refused + `","message":"refused"}`))
		case "folders":
			_, _ = w.Write([]byte(`{"folders":[{"path":"/state/mira/data"}]}`))
		case "remove":
			if !noTrash {
				daemon.Handler().ServeHTTP(w, r)
				return
			}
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
	service := app.NewPlaceService(place.New(nil), nil, nil, nil)
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	checked, err := service.CheckDelete(t.Context(), "mira", false)
	require.NoError(t, err)
	assert.Equal(t, app.DeleteCheck{TrashUnavailable: true}, checked)
	// For good needs no trash.
	checked, err = service.CheckDelete(t.Context(), "mira", true)
	require.NoError(t, err)
	assert.Equal(t, app.DeleteCheck{}, checked)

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
	}, nil)

	require.NoError(t, service.OpenBotFolders(t.Context(), "mira"))

	assert.Equal(t, []string{"/state/mira/data"}, opened)
}

// A screen that hid what it could not read would say nothing is left.
func TestBotFolders_LeftOnesOfADaemonThatIsNotThereAreAFailure(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))

	_, err := app.NewPlaceService(place.New(nil), nil, nil, nil).LeftFolders(t.Context())

	require.ErrorIs(t, err, place.ErrUnreachable)
}

// endedChats records what a delete does with the Bot's chat.
type endedChats struct{ did []string }

func (c *endedChats) DeleteChat(_ context.Context, bot string) (message.Deletion, error) {
	c.did = append(c.did, "delete "+bot)
	return message.Deletion{}, nil
}

func (c *endedChats) SetChat(_ context.Context, bot string, change message.ChatChange) error {
	if change.Archived != nil && *change.Archived {
		c.did = append(c.did, "archive "+bot)
	}
	return nil
}

// takenBack records whose secrets a delete took back.
type takenBack struct {
	bots []string
	err  error
}

func (b *takenBack) TakeAllBack(_ context.Context, bot string) error {
	b.bots = append(b.bots, bot)
	return b.err
}

func (b *takenBack) ForgetGrants(context.Context, string) error {
	return errors.New("a bot of a daemon is not forgotten")
}

func TestBotFolders_TheDeleteEndsTheChatAsItWasAsked(t *testing.T) {
	for name, test := range map[string]struct {
		conversations bool
		want          string
	}{
		"deleting the conversations too": {true, "delete mira"},
		"keeping them":                   {false, "archive mira"},
	} {
		t.Run(name, func(t *testing.T) {
			serveFolderDaemon(t, false, v1alpha1.ErrTrashUnavailable)
			ended := &endedChats{}
			taken := &takenBack{}
			service := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithChats(ended), app.WithSecrets(taken))
			require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
				Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
				Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
			}))

			deleted, err := service.DeleteAfterTask(t.Context(), "mira",
				place.FolderRemoval{Permanent: true, Conversations: test.conversations})

			require.NoError(t, err)
			assert.True(t, deleted.Deleted)
			assert.Equal(t, []string{test.want}, ended.did)
			assert.Equal(t, []string{"mira"}, taken.bots, "no secret stays given to it")
		})
	}
}

func TestBotFolders_ABotWhoseSecretsStayGivenIsNotDeleted(t *testing.T) {
	serveFolderDaemon(t, false, v1alpha1.ErrTrashUnavailable)
	taken := &takenBack{err: errors.New("the gateway keeps it")}
	client := place.New(nil)
	service := app.NewPlaceService(client, nil, nil, nil, app.WithSecrets(taken))
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	deleted, err := service.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{Permanent: true})

	require.NoError(t, err)
	assert.Equal(t, app.DeleteAnswer{Left: place.StepSecrets}, deleted)
	_, err = client.Describe(t.Context(), "mira")
	assert.NoError(t, err, "the bot is kept")
}

func TestBotFolders_SomethingMountedIsSaidBeforeAnythingStops(t *testing.T) {
	serveFolderDaemon(t, true, v1alpha1.ErrFolderMounted)
	service := app.NewPlaceService(place.New(nil), nil, nil, nil)
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	checked, err := service.CheckDelete(t.Context(), "mira", false)

	require.NoError(t, err)
	assert.Equal(t, app.DeleteCheck{Mounted: true}, checked)
}

func TestBotStops_ABotItsOwnerStartsOrStopsIsNoLongerKept(t *testing.T) {
	for name, act := range map[string]func(*testing.T, *app.PlaceService){
		"stopped": func(t *testing.T, s *app.PlaceService) {
			_, err := s.Stop(t.Context(), "mira", place.StopNow)
			require.NoError(t, err)
		},
		"started": func(t *testing.T, s *app.PlaceService) {
			_, err := s.Start(t.Context(), "mira")
			require.NoError(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			serveFolderDaemon(t, false, "")
			db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			stops := stoppedsqlite.New(db)
			service := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithStops(stops))
			require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
				Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
				Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
			}))
			require.NoError(t, stops.Keep(t.Context(), []stopped.Bot{{Name: "mira"}, {Name: "ben", Seat: "s2"}}))
			require.NoError(t, stops.Keep(t.Context(), []stopped.Bot{{Name: "ben", Seat: "s3"}}))

			act(t, service)

			left, err := stops.List(t.Context())
			require.NoError(t, err)
			assert.Equal(t, []stopped.Bot{{Name: "ben", Seat: "s3"}}, left)
		})
	}
}

// manyChats is a hub whose bot has a first chat and two more.
type manyChats struct {
	message.Service
	did []string
	// fails is the chat whose deletion fails.
	fails string
}

func (m *manyChats) Chats(context.Context, string) ([]message.Chat, error) {
	return []message.Chat{
		{ID: "mira", Bot: "mira", First: true}, {ID: "second", Bot: "mira"}, {ID: "third", Bot: "mira"},
	}, nil
}

func (m *manyChats) Chat(_ context.Context, id string) (message.Chat, error) {
	return message.Chat{ID: id, Bot: "mira"}, nil
}

func (m *manyChats) DeleteChat(_ context.Context, chat string) (message.Deletion, error) {
	m.did = append(m.did, "delete "+chat)
	if chat == m.fails {
		// As one whose words are gone and whose cards stayed.
		return message.Deletion{BotRemoved: true}, errors.New("cannot")
	}
	return message.Deletion{BotRemoved: chat == "second"}, nil
}

func (m *manyChats) SetChat(_ context.Context, chat string, change message.ChatChange) error {
	if change.Archived != nil && *change.Archived {
		m.did = append(m.did, "archive "+chat)
	}
	return nil
}

func TestBotFolders_TheDeleteEndsEveryChatOfTheBot(t *testing.T) {
	for name, test := range map[string]struct {
		conversations bool
		want          []string
	}{
		"deleting the conversations too": {true, []string{"delete second", "delete third", "delete mira"}},
		"keeping them":                   {false, []string{"archive second", "archive third", "archive mira"}},
	} {
		t.Run(name, func(t *testing.T) {
			serveFolderDaemon(t, false, v1alpha1.ErrTrashUnavailable)
			chats := &manyChats{}
			service := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithChats(app.NewMessageService(chats)))
			require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
				Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
				Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
			}))

			deleted, err := service.DeleteAfterTask(t.Context(), "mira",
				place.FolderRemoval{Permanent: true, Conversations: test.conversations})

			require.NoError(t, err)
			assert.Equal(t, test.want, chats.did)
			assert.Equal(t, test.conversations, deleted.Kept.BotRemoved, "what any chat left is said")
		})
	}
}

// A delete of the bot that fails part way says what the chats already
// gone left: they are not there to be asked again.
func TestBotFolders_ADeleteThatFailsSaysWhatTheChatsGoneLeft(t *testing.T) {
	for _, fails := range []string{"second", "third", "mira"} {
		serveFolderDaemon(t, false, v1alpha1.ErrTrashUnavailable)
		chats := &manyChats{fails: fails}
		service := app.NewPlaceService(place.New(nil), nil, nil, nil, app.WithChats(app.NewMessageService(chats)))
		require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
			Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
			Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
		}))

		deleted, err := service.DeleteAfterTask(t.Context(), "mira",
			place.FolderRemoval{Permanent: true, Conversations: true})

		require.NoError(t, err)
		assert.NotEmpty(t, deleted.Left)
		assert.True(t, deleted.Kept.BotRemoved, "failing at %s", fails)
	}
}

func (c *endedChats) EndDeletion(context.Context, string) error { return nil }

func (m *manyChats) EndDeletion(context.Context, string) error { return nil }
