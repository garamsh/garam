package scenario_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// unsaid is a daemon that does not say how it runs its bots.
type unsaid struct {
	app.SeatPlace
}

func (u unsaid) Daemon(context.Context) (place.DaemonStatus, error) {
	return place.DaemonStatus{}, errors.New("no daemon")
}

func wait(t *testing.T, s *story, bot string) error {
	t.Helper()
	s.serve(t)
	s.chat(t, bot, "look again later")
	turn := s.wake(t, bot)
	_, err := s.hub.Messages.AddWait(t.Context(), bot, turn.id, message.When{After: time.Hour})
	return err
}

// TestOwnWakes_TheAppsHubRefusesARegisteredBot holds ADR-0450 decision 6
// for a wait of a bot's own, which isolation does not decide.
func TestOwnWakes_TheAppsHubRefusesARegisteredBot(t *testing.T) {
	s, _, reg := registeredScout(t)

	assert.ErrorContains(t, wait(t, s, reg.Bot), "garam does not wake you")
}

// A daemon that cannot be asked is no reason to refuse a wait, which
// wakes a bot with isolation or without (ADR-0451 decision 11).
func TestOwnWakes_TheAppsHubTakesAWaitWhereIsolationCannotBeTold(t *testing.T) {
	s := beginWith(t, func(p *app.HubParts) { p.Seats = unsaid{p.Daemon} })
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)

	assert.NoError(t, wait(t, s, "mira"))
}

// switching is a daemon that says how a bot's isolation stands as the
// test sets it.
type switching struct {
	app.SeatPlace
	stands *string
}

func (s switching) Isolation(context.Context, string) (string, error) { return *s.stands, nil }

// TestOwnWakes_TheAppsHubDropsAWaitASwitchOvertook holds ADR-0451 for a
// wait in the hub as the app wires it.
func TestOwnWakes_TheAppsHubDropsAWaitASwitchOvertook(t *testing.T) {
	stands := "one"
	s := beginWith(t, func(p *app.HubParts) { p.Seats = switching{SeatPlace: p.Daemon, stands: &stands} })
	_, err := s.hub.Participants.CreateBot(t.Context(), participant.NewBot{Name: "mira", SOUL: "You help."})
	require.NoError(t, err)
	require.NoError(t, wait(t, s, "mira"))
	s.deliver(t)
	held, err := s.hub.Messages.HeldWaits(t.Context())
	require.NoError(t, err)
	require.Len(t, held, 1)

	stands = "two"
	s.deliver(t)

	held, err = s.hub.Messages.HeldWaits(t.Context())
	require.NoError(t, err)
	assert.Empty(t, held)
}
