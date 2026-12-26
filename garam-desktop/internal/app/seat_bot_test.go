package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// seatedBots are the bots that fill a seat.
type seatedBots map[string]bool

func (s seatedBots) Seated(_ context.Context, bot string) (bool, error) { return s[bot], nil }

type engineSet struct {
	participant.Service
	set []string
}

func (seatedBots) BotDeleted(context.Context, string) error { return nil }

func (seatedBots) Started(context.Context, string) error { return nil }

// unreleased cannot connect a started bot again.
type unreleased struct{ seatedBots }

func (unreleased) Started(context.Context, string) error { return errors.New("the database is locked") }

// gives notes the bots whose seat it was told to give up, and those it
// was told were started.
type gives struct {
	seatedBots
	gone    []string
	started []string
}

func (g *gives) Started(_ context.Context, bot string) error {
	g.started = append(g.started, bot)
	return nil
}

func (g *gives) BotDeleted(_ context.Context, bot string) error {
	g.gone = append(g.gone, bot)
	return nil
}

func (e *engineSet) SetEngine(_ context.Context, bot, engine string) (participant.Participant, error) {
	e.set = append(e.set, bot+":"+engine)
	return participant.Participant{}, nil
}

func TestUpdateBot_KeepsWhatASeatGivesItsBot(t *testing.T) {
	serveReference(t)
	service := app.NewPlaceService(place.New(nil), nil, nil, seatedBots{"mira": true})
	form := place.Settings{
		Definition:  place.Definition{Role: "Reviewer", Soul: "You review.", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}
	require.NoError(t, service.CreateBot(t.Context(), "mira", form))

	told := form
	told.Definition.Soul = "You deploy."
	_, err := service.UpdateBot(t.Context(), "mira", told)
	assert.ErrorIs(t, err, registeredbot.ErrSeatInstructions)
	standing := form
	standing.Definition.Instructions = "Deploy too."
	_, err = service.UpdateBot(t.Context(), "mira", standing)
	assert.ErrorIs(t, err, registeredbot.ErrSeatInstructions)
	moved := form
	moved.Definition.Harness = "opencode"
	_, err = service.UpdateBot(t.Context(), "mira", moved)
	assert.ErrorIs(t, err, registeredbot.ErrSeatEngine)

	form.Definition.Role, form.Definition.Harness = "Engineer", "codex"
	_, err = service.UpdateBot(t.Context(), "mira", form)
	require.NoError(t, err)
	read, err := service.Settings(t.Context(), "mira")
	require.NoError(t, err)
	assert.Equal(t, "You review.", read.Settings.Definition.Soul)
	assert.Equal(t, "Engineer", read.Settings.Definition.Role)
}

func TestSetEngine_KeepsASeatBotOnASeatEngine(t *testing.T) {
	engines := &engineSet{}
	service := app.NewParticipantService(engines, nil, seatedBots{"mira": true})

	_, err := service.SetEngine(t.Context(), "mira", "opencode")
	assert.ErrorIs(t, err, registeredbot.ErrSeatEngine)
	_, err = service.SetEngine(t.Context(), "mira", "codex")
	require.NoError(t, err)
	_, err = service.SetEngine(t.Context(), "ada", "opencode")
	require.NoError(t, err)

	assert.Equal(t, []string{"mira:codex", "ada:opencode"}, engines.set)
}

func TestDeleteAfterTask_GivesUpTheSeatOfTheBotItDeleted(t *testing.T) {
	serveReference(t)
	seats := &gives{}
	service := app.NewPlaceService(place.New(nil), nil, nil, seats)
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))
	assert.Empty(t, seats.gone)

	deleted, err := service.DeleteAfterTask(t.Context(), "mira", place.FolderRemoval{})

	require.NoError(t, err)
	require.True(t, deleted.Deleted)
	assert.Equal(t, []string{"mira"}, seats.gone)
}

func TestStart_TellsTheSeatsThatItsOwnerStartedTheBot(t *testing.T) {
	serveReference(t)
	seats := &gives{}
	service := app.NewPlaceService(place.New(nil), nil, nil, seats)
	require.NoError(t, service.CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	_, err := service.Start(t.Context(), "mira")
	require.NoError(t, err)

	assert.Equal(t, []string{"mira"}, seats.started)
}

func TestStart_AnswersABotThatStartedAndWasNotConnectedAgain(t *testing.T) {
	serveReference(t)
	service := app.NewPlaceService(place.New(nil), nil, nil, unreleased{})
	require.NoError(t, app.NewPlaceService(place.New(nil), nil, nil, nil).CreateBot(t.Context(), "mira", place.Settings{
		Definition:  place.Definition{Role: "Game Lead", Harness: "claude-code"},
		Environment: place.Environment{Files: "Bot", Size: place.StandardClass},
	}))

	answer, err := service.Start(t.Context(), "mira")

	require.NoError(t, err)
	assert.True(t, answer.NotReconnected)
}
