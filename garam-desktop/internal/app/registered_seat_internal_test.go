package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// seatPlace holds one account and the Bots named in held.
type seatPlace struct {
	SeatPlace
	held map[string]bool
}

func (p seatPlace) EngineAccounts(context.Context, string) ([]place.EngineAccount, error) {
	return []place.EngineAccount{{ID: "work"}}, nil
}

func (p seatPlace) Describe(_ context.Context, name string) (place.Described, error) {
	if !p.held[name] {
		return place.Described{}, place.ErrNotFound
	}
	return place.Described{}, nil
}

// madeAlready is a hub that holds every identifier asked for.
type madeAlready struct {
	participant.Service
	id string
}

func (m *madeAlready) CreateBot(_ context.Context, b participant.NewBot) (participant.Participant, error) {
	m.id = b.ID
	return participant.Participant{}, participant.ErrTaken
}

func (m *madeAlready) Repair(context.Context) error { return nil }

func (m *madeAlready) List(context.Context) ([]participant.Participant, error) {
	return []participant.Participant{{ID: m.id, Kind: participant.KindBot}}, nil
}

func TestSettle_RefusesAnAccountThisPCDoesNotHold(t *testing.T) {
	h := registeredHub{seats: seatPlace{}}

	_, err := h.Settle(t.Context(), registeredbot.Choice{Engine: "claude-code", Account: "gone"})
	assert.ErrorContains(t, err, "no such account")
	_, err = h.Settle(t.Context(), registeredbot.Choice{Engine: "claude-code", Account: "work"})
	assert.NoError(t, err)
}

func TestCreateSeatBot_AnswersTheBotAnEarlierTryMade(t *testing.T) {
	b := registeredbot.SeatBot{Name: "Reviewer", Key: "ABCDEFGHIJ"}
	made := &madeAlready{}
	held := seatPlace{held: map[string]bool{"reviewer-abcdefgh": true}}

	id, err := registeredHub{participants: made, seats: held}.CreateSeatBot(t.Context(), b)
	require.NoError(t, err)
	assert.Equal(t, "reviewer-abcdefgh", id)

	_, err = registeredHub{participants: made, seats: seatPlace{}}.CreateSeatBot(t.Context(), b)
	assert.ErrorIs(t, err, registeredbot.ErrBotGone)
}
