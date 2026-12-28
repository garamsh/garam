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

func (p seatPlace) RequireSandbox(context.Context, string) error { return nil }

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
// sandboxing notes the bots made to require a sandbox, which refuses
// with err, and the ones retired.
type sandboxing struct {
	seatPlace
	participant.Service
	err            error
	asked, retired []string
	made           []participant.NewBot
}

func (s *sandboxing) RequireSandbox(_ context.Context, name string) error {
	s.asked = append(s.asked, name)
	return s.err
}

func (s *sandboxing) CreateBot(_ context.Context, b participant.NewBot) (participant.Participant, error) {
	s.made = append(s.made, b)
	return participant.Participant{ID: b.ID}, nil
}

func (s *sandboxing) Retire(_ context.Context, id string) error {
	s.retired = append(s.retired, id)
	return nil
}

func TestCreateSeatBot_KeepsNoBotThatCannotBeMadeToRequireASandbox(t *testing.T) {
	b := registeredbot.SeatBot{Name: "Reviewer", Key: "ABCDEFGHIJ"}
	for name, refused := range map[string]error{"kept": nil, "refused": errors.New("no")} {
		t.Run(name, func(t *testing.T) {
			p := &sandboxing{err: refused}

			_, err := registeredHub{participants: p, seats: p}.CreateSeatBot(t.Context(), b)

			assert.Equal(t, []string{"reviewer-abcdefgh"}, p.asked)
			require.Len(t, p.made, 1)
			assert.True(t, p.made[0].Sandboxed, "made so, and not only asked after")
			if refused == nil {
				require.NoError(t, err)
				assert.Empty(t, p.retired)
				return
			}
			require.Error(t, err)
			assert.Equal(t, p.asked, p.retired)
		})
	}
}

func TestRequireSandbox_SaysABusyBotAndPassesOverAGoneOne(t *testing.T) {
	b := &sandboxing{err: place.ErrBotBusy}
	assert.ErrorIs(t, registeredHub{seats: b}.RequireSandbox(t.Context(), "b1"), registeredbot.ErrBotBusy)

	b.err = place.ErrNotFound
	assert.NoError(t, registeredHub{seats: b}.RequireSandbox(t.Context(), "b1"))
}

type daemonSays struct {
	SeatPlace
	status place.DaemonStatus
	err    error
}

func (d daemonSays) Daemon(context.Context) (place.DaemonStatus, error) { return d.status, d.err }

// A letter goes with no allow only to a bot the daemon says is isolated
// (ADR-0453), so what does not say counts as not.
func TestIsolatedBots(t *testing.T) {
	cases := map[string]struct {
		seats     SeatPlace
		on, known bool
	}{
		"no sandbox off":          {daemonSays{status: place.DaemonStatus{DeveloperModeKnown: true}}, true, true},
		"developer mode":          {daemonSays{status: place.DaemonStatus{DeveloperModeKnown: true, DeveloperMode: true}}, false, true},
		"its own isolation off":   {daemonSays{status: place.DaemonStatus{DeveloperModeKnown: true, DeveloperMode: true, Unisolated: []string{"mira"}}}, false, true},
		"another's isolation off": {daemonSays{status: place.DaemonStatus{DeveloperModeKnown: true, DeveloperMode: true, Unisolated: []string{"noah"}}}, true, true},
		"does not say":            {daemonSays{}, false, false},
		"cannot be read":          {daemonSays{err: errors.New("down")}, false, false},
		"no daemon":               {nil, false, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			on, known := isolatedBots(tc.seats)(t.Context(), "mira")
			assert.Equal(t, tc.on, on)
			assert.Equal(t, tc.known, known)
		})
	}
}

func TestCreateBot_MakesARegisteredBotThatRequiresASandbox(t *testing.T) {
	bots := &sandboxing{}
	h := registeredHub{participants: bots}

	_, err := h.CreateBot(t.Context(), "Reviewer", "Review.", "")
	require.NoError(t, err)

	require.Len(t, bots.made, 1)
	assert.True(t, bots.made[0].Sandboxed)
}
