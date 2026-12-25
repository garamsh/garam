package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
	"github.com/garamsh/garam/lib/errorx"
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

// adopter notes what is written of a bot's memory, and refuses a page
// written before as one forgotten.
type adopter struct{ written []document.Adopted }

func (a *adopter) AdoptMemory(_ context.Context, _ string, p document.Adopted) error {
	if p.Moved {
		return document.ErrForgotten
	}
	a.written = append(a.written, p)
	return nil
}

func TestKeepMemory_WritesOnlyForABotThisPCHoldsAsTheKindThePageIs(t *testing.T) {
	memory := &adopter{}
	h := registeredHub{memory: memory, seats: seatPlace{held: map[string]bool{"b1": true}}}
	page := registeredbot.KeptPage{ID: "p", Under: "u", Name: "Work", Body: "{}"}

	assert.ErrorIs(t, h.KeepMemory(t.Context(), "gone", page), registeredbot.ErrBotGone)
	assert.Empty(t, memory.written)

	require.NoError(t, h.KeepMemory(t.Context(), "b1", page))
	drawer, canvas, broken := page, page, page
	drawer.Drawer = true
	canvas.Canvas, canvas.Body = true, ""
	broken.Canvas, broken.Body = true, "not a canvas"
	for _, p := range []registeredbot.KeptPage{drawer, canvas, broken} {
		require.NoError(t, h.KeepMemory(t.Context(), "b1", p))
	}
	var types []document.NodeType
	for _, w := range memory.written {
		types = append(types, w.Type)
	}
	assert.Equal(t, []document.NodeType{
		document.NodePage, document.NodeDrawer, document.NodeCanvas, document.NodePage,
	}, types)

	page.Moved = true
	assert.ErrorIs(t, h.KeepMemory(t.Context(), "b1", page), registeredbot.ErrForgotten)
}

// refusing answers err to each page of memory written.
type refusing struct{ err error }

func (r refusing) AdoptMemory(context.Context, string, document.Adopted) error { return r.err }

func TestKeepMemory_SaysAPageIsRefusedOnlyForWhatItHolds(t *testing.T) {
	for name, c := range map[string]struct {
		err     error
		refused bool
	}{
		"too large":        {err: document.ErrTooLarge, refused: true},
		"the disk is full": {err: errors.New("no space left on device")},
		"locked":           {err: errorx.New(errorx.KindUnavailable, "locked")},
	} {
		t.Run(name, func(t *testing.T) {
			h := registeredHub{memory: refusing{c.err}}

			err := h.KeepMemory(t.Context(), "b1", registeredbot.KeptPage{ID: "p", Name: "Work"})

			require.ErrorIs(t, err, c.err)
			assert.Equal(t, c.refused, errors.Is(err, registeredbot.ErrPageRefused))
		})
	}
}

// running is a place whose bots run or are stopped, and notes those it
// stops and starts.
type running struct {
	seatPlace
	EgressPlace
	stopped         bool
	halted, started []string
}

func (r *running) Describe(context.Context, string) (place.Described, error) {
	return place.Described{Stopped: r.stopped}, nil
}

func (r *running) Halt(_ context.Context, name string) error {
	r.halted = append(r.halted, name)
	return nil
}

func (r *running) Start(_ context.Context, name string) (place.Bot, error) {
	r.started = append(r.started, name)
	return place.Bot{}, nil
}

func TestHold_StopsOnlyABotThatRunsAndStartsThatOneAgain(t *testing.T) {
	for name, stopped := range map[string]bool{"running": false, "stopped": true} {
		t.Run(name, func(t *testing.T) {
			p := &running{stopped: stopped}

			resume, err := registeredHub{seats: p, egress: p}.Hold(t.Context(), "b1")
			require.NoError(t, err)
			require.NoError(t, resume(t.Context()))

			if stopped {
				assert.Empty(t, p.halted)
				assert.Empty(t, p.started)
				return
			}
			assert.Equal(t, []string{"b1"}, p.halted)
			assert.Equal(t, []string{"b1"}, p.started)
		})
	}
}
