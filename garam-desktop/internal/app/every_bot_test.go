package app_test

import (
	"context"
	"errors"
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
	// down says what TakeDown was asked, and fails is what it answers.
	asked []bool
	fails error
}

func (o *orgBots) List(context.Context) ([]registeredbot.Registration, error) { return o.all, nil }

func (o *orgBots) TakeDown(_ context.Context, reached bool) error {
	o.asked = append(o.asked, reached)
	return o.fails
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

	require.NoError(t, every.RemoveAll(t.Context()))

	left := listing(t).Bots
	require.Len(t, left, 1, "the organization's is its own to take down")
	assert.Equal(t, "ada", left[0].Name)
	assert.ElementsMatch(t, []string{"archive mira", "archive noor", "archive ada", "archive eve"}, chats.done,
		"one whose registration ended goes with the disk too")
	assert.Equal(t, []bool{true}, org.asked)
	assert.Equal(t, map[string]string{"ada": adas}, garam.held)
	require.NoError(t, every.RemoveAll(t.Context()), "asked again")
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

	err := every.RemoveAll(t.Context())

	var left *app.BotsLeft
	require.ErrorAs(t, err, &left)
	assert.Equal(t, []string{"noor"}, left.Bots)
	assert.Empty(t, org.asked)
	require.Len(t, listing(t).Bots, 1)
	chats.fails = ""
	require.NoError(t, every.RemoveAll(t.Context()))
	assert.Empty(t, listing(t).Bots)
}

func TestEveryBot_RemovesWhatIsKeptOfThemWhereTheDaemonIsNotReached(t *testing.T) {
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
	garam, org, _, every, chats := everyBot(t)
	org.all = []registeredbot.Registration{{ID: "r1", Bot: "ada", State: registeredbot.StateActive}}
	garam.held = map[string]string{"mira": "grn:root/iam/bot/mira-1", "noor": "grn:root/iam/bot/noor-2", "kept": "grn:root/iam/bot/kept-3"}

	require.NoError(t, every.RemoveAll(t.Context()))

	assert.ElementsMatch(t, []string{"archive mira", "archive noor", "archive ada"}, chats.done)
	assert.Equal(t, []bool{false}, org.asked)
	assert.Equal(t, map[string]string{"kept": "grn:root/iam/bot/kept-3"}, garam.held,
		"garam's records go now, with no daemon to ask")
}

func TestEveryBot_FailsWhereAnOrganizationsBotIsLeft(t *testing.T) {
	serveReference(t)
	_, org, _, every, _ := everyBot(t)
	org.fails = errors.New("it goes on")

	require.ErrorContains(t, every.RemoveAll(t.Context()), "it goes on")
}

// gatewayGone takes no grant back without failing as it is told to.
type gatewayGone struct{ err error }

func (g gatewayGone) TakeAllBack(context.Context, string) error { return g.err }

func TestEveryBot_KeepsABotWhoseSecretsWereNotTakenBack(t *testing.T) {
	for name, c := range map[string]struct {
		reached bool
		err     error
		left    bool
	}{
		"the gateway goes with the disk":   {false, place.ErrUnreachable, false},
		"the hub did not take them back":   {false, errors.New("the hub is shut"), true},
		"the gateway of a Linux that runs": {true, place.ErrUnreachable, true},
	} {
		t.Run(name, func(t *testing.T) {
			if c.reached {
				serveReference(t)
			} else {
				t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "none.sock"))
			}
			garam := &garamBots{held: map[string]string{}}
			personal := app.NewPersonalBotService(place.New(nil), noNames{}, noRegistrations{}, garam, nil)
			places := app.NewPlaceService(place.New(nil), personal, nil, nil, app.WithSecrets(gatewayGone{c.err}))
			if c.reached {
				require.NoError(t, places.CreateBot(t.Context(), "mira", place.Settings{
					Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
					Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
				}))
			}
			org := &orgBots{}
			err := app.EveryBotOf(places, personal, org, hubNames{"mira"}).RemoveAll(t.Context())
			assert.Equal(t, c.left, err != nil, "%v", err)
		})
	}
}
