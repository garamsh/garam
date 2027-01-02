package app_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// orgBots is the organization's bots of this PC.
type orgBots struct {
	registeredbot.Service
	all []registeredbot.Registration
	// asked is what TakeDown was asked, and fails what it answers.
	asked []bool
	fails error
}

func (o *orgBots) List(context.Context) ([]registeredbot.Registration, error) { return o.all, nil }

func (o *orgBots) TakeDown(ctx context.Context, reached bool, ended func(context.Context, string) error) ([]string, error) {
	o.asked = append(o.asked, reached)
	var left []string
	var failed error
	for _, r := range o.all {
		if r.Bot == "" || r.Gone {
			continue
		}
		err := o.fails
		if err == nil {
			err = ended(ctx, r.Bot)
		}
		if err != nil {
			left, failed = append(left, r.Bot), errors.Join(failed, err)
		}
	}
	return left, failed
}

// removeAll removes every bot as the setup of garam's Linux does.
func removeAll(t *testing.T, every app.EveryBot) error {
	t.Helper()
	reached, err := every.Reached(t.Context())
	require.NoError(t, err)
	return every.RemoveAll(t.Context(), reached)
}

// hubNames are the participants the hub keeps.
type hubNames []string

func (h hubNames) List(context.Context) ([]participant.Participant, error) {
	all := []participant.Participant{{ID: "owner", Kind: participant.KindPerson}}
	for _, name := range h {
		all = append(all, participant.Participant{ID: name, Kind: participant.KindBot})
	}
	return all, nil
}

// ended notes the chats that were archived, and fails the one it is told
// to.
type ended struct {
	done  []string
	fails string
}

func (e *ended) DeleteChat(context.Context, string) (message.Deletion, error) {
	return message.Deletion{}, errors.New("no chat is deleted")
}

func (e *ended) SetChat(_ context.Context, with string, change message.ChatChange) error {
	if with == e.fails {
		return errors.New("the chat is busy")
	}
	if change.Archived != nil && *change.Archived {
		e.done = append(e.done, "archive "+with)
	}
	return nil
}

func everyBot(t *testing.T) (*garamBots, *orgBots, *app.PlaceService, app.EveryBot, *ended) {
	t.Helper()
	garam := &garamBots{held: map[string]string{}}
	org := &orgBots{}
	chats := &ended{}
	personal := app.NewPersonalBotService(place.New(nil), noNames{}, org, garam,
		app.OpenPersonalRemovals(filepath.Join(t.TempDir(), "removals.json")))
	places := app.NewPlaceService(place.New(nil), personal, nil, nil, app.WithChats(chats))
	return garam, org, places, app.EveryBotOf(places, personal, org, hubNames{"mira", "noor", "ada"}), chats
}

func TestEveryBot_DeletesThePersonsBotsAndTakesTheOrganizationsOff(t *testing.T) {
	serveReference(t)
	garam, org, places, every, chats := everyBot(t)
	form := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}
	for _, name := range []string{"mira", "noor", "ada"} {
		require.NoError(t, places.CreateBot(t.Context(), name, form))
	}
	org.all = []registeredbot.Registration{
		{ID: "r1", Bot: "ada", State: registeredbot.StateActive},
		{ID: "r2", Bot: "eve", State: registeredbot.StateEnded},
		{ID: "r3", Bot: "old", State: registeredbot.StateActive, Gone: true},
		{ID: "r4", State: registeredbot.StateRequested},
	}
	adas := garam.held["ada"]
	theirs, err := every.Organizations(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, theirs)

	require.NoError(t, removeAll(t, every))

	left := listing(t).Bots
	require.Len(t, left, 1, "the organization's is its own to take down")
	assert.Equal(t, "ada", left[0].Name)
	assert.ElementsMatch(t, []string{"archive mira", "archive noor", "archive ada", "archive eve"}, chats.done,
		"one whose registration ended goes with the disk too")
	assert.Equal(t, []bool{true}, org.asked)
	assert.Equal(t, map[string]string{"ada": adas}, garam.held)
	require.NoError(t, removeAll(t, every), "asked again")
}

func TestEveryBot_SaysWhichAreLeftAndLeavesTheOrganizationsBe(t *testing.T) {
	serveReference(t)
	garam := &garamBots{held: map[string]string{}}
	org := &orgBots{}
	chats := &ended{fails: "noor"}
	personal := app.NewPersonalBotService(place.New(nil), noNames{}, org, garam, nil)
	places := app.NewPlaceService(place.New(nil), personal, nil, nil, app.WithChats(chats))
	every := app.EveryBotOf(places, personal, org, hubNames{})
	form := place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}
	for _, name := range []string{"mira", "noor"} {
		require.NoError(t, places.CreateBot(t.Context(), name, form))
	}

	err := removeAll(t, every)

	var left *app.BotsLeft
	require.ErrorAs(t, err, &left)
	assert.Equal(t, []string{"noor"}, left.Bots)
	assert.Empty(t, org.asked)
	require.Len(t, listing(t).Bots, 1)
	chats.fails = ""
	require.NoError(t, removeAll(t, every))
	assert.Empty(t, listing(t).Bots)
}

func TestEveryBot_RemovesWhatIsKeptOfThemWhereTheDaemonIsNotReached(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
	garam, org, _, every, chats := everyBot(t)
	org.all = []registeredbot.Registration{{ID: "r1", Bot: "ada", State: registeredbot.StateActive}}
	garam.held = map[string]string{"mira": "grn:root/iam/bot/mira-1", "noor": "grn:root/iam/bot/noor-2", "kept": "grn:root/iam/bot/kept-3"}

	require.NoError(t, removeAll(t, every))

	assert.ElementsMatch(t, []string{"archive mira", "archive noor", "archive ada"}, chats.done)
	assert.Equal(t, []bool{false}, org.asked)
	assert.Equal(t, map[string]string{"kept": "grn:root/iam/bot/kept-3"}, garam.held,
		"garam's records go now, with no daemon to ask")
}

func TestEveryBot_FailsWhereAnOrganizationsBotIsLeft(t *testing.T) {
	serveReference(t)
	_, org, _, every, _ := everyBot(t)
	org.all = []registeredbot.Registration{{ID: "r1", Bot: "ada", State: registeredbot.StateActive}}
	org.fails = errors.New("it goes on")

	err := removeAll(t, every)

	require.ErrorContains(t, err, "it goes on")
	var left *app.BotsLeft
	require.ErrorAs(t, err, &left)
	assert.Equal(t, []string{"ada"}, left.Bots)
}

// gatewayGone takes no grant back without failing as it is told to, and
// forget is what the hub alone says.
type gatewayGone struct{ err, forget error }

func (g gatewayGone) TakeAllBack(context.Context, string) error { return g.err }

func (g gatewayGone) ForgetGrants(context.Context, string) error { return g.forget }

func TestEveryBot_KeepsABotWhoseSecretsWereNotTakenBack(t *testing.T) {
	for name, c := range map[string]struct {
		reached bool
		gone    gatewayGone
		left    bool
	}{
		"the gateway goes with the disk":   {false, gatewayGone{err: place.ErrUnreachable}, false},
		"the hub did not take them back":   {false, gatewayGone{forget: errors.New("the hub is shut")}, true},
		"the gateway of a Linux that runs": {true, gatewayGone{err: place.ErrUnreachable}, true},
	} {
		t.Run(name, func(t *testing.T) {
			if c.reached {
				serveReference(t)
			} else {
				t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
			}
			garam := &garamBots{held: map[string]string{}}
			personal := app.NewPersonalBotService(place.New(nil), noNames{}, noRegistrations{}, garam, nil)
			places := app.NewPlaceService(place.New(nil), personal, nil, nil, app.WithSecrets(c.gone))
			if c.reached {
				require.NoError(t, places.CreateBot(t.Context(), "mira", place.Settings{
					Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
					Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
				}))
			}
			org := &orgBots{}
			err := removeAll(t, app.EveryBotOf(places, personal, org, hubNames{"mira"}))
			assert.Equal(t, c.left, err != nil, "%v", err)
		})
	}
}

// One of another release runs its bots, and is not taken for gone.
func TestEveryBot_DoesNotTakeADaemonOfAnotherReleaseForGone(t *testing.T) {
	serveDaemon(t, http.StatusOK, `{"versions":[{"version":"v1alpha1","specRelease":"0.0.9"}]}`)
	_, _, _, every, _ := everyBot(t)

	reached, err := every.Reached(t.Context())

	require.ErrorIs(t, err, place.ErrUnsupported)
	assert.False(t, reached)
}

// A record that garam was not told to delete with no network is deleted
// after a restart, on a PC whose bots went with their disk.
func TestEveryBot_DeletesGaramsRecordsOnceItIsReachedAgain(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
	garam := &garamBots{
		held: map[string]string{"mira": "grn:root/iam/bot/mira-1", "noor": "grn:root/iam/bot/noor-2"},
		down: errors.New("no network"),
		// A record that names no PC may be of a bot of another PC.
		unplaced: map[string]bool{"noor": true},
	}
	kept := filepath.Join(t.TempDir(), "removals.json")
	personal := app.NewPersonalBotService(place.New(nil), noNames{}, &orgBots{}, garam, app.OpenPersonalRemovals(kept))
	places := app.NewPlaceService(place.New(nil), personal, nil, nil)
	require.NoError(t, removeAll(t, app.EveryBotOf(places, personal, &orgBots{}, hubNames{"mira", "noor"})))
	require.Len(t, garam.held, 2)

	garam.down = nil
	gone := app.LinuxBots{Daemon: place.New(nil), Gone: func() bool { return true }}
	app.NewPersonalBotService(gone, noNames{}, &orgBots{}, garam, app.OpenPersonalRemovals(kept)).Retry(t.Context())

	assert.Equal(t, map[string]string{"noor": "grn:root/iam/bot/noor-2"}, garam.held)
}

func TestEveryBot_ArchivesEveryChatOfABot(t *testing.T) {
	serveReference(t)
	org := &orgBots{}
	chats := &manyChats{}
	personal := app.NewPersonalBotService(place.New(nil), noNames{}, org, &garamBots{held: map[string]string{}}, nil)
	places := app.NewPlaceService(place.New(nil), personal, nil, nil, app.WithChats(app.NewMessageService(chats)))
	require.NoError(t, places.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	require.NoError(t, removeAll(t, app.EveryBotOf(places, personal, org, hubNames{})))

	assert.Subset(t, chats.did, []string{"archive second", "archive third", "archive mira"})
}

func (e *ended) EndDeletion(context.Context, string) error { return nil }
