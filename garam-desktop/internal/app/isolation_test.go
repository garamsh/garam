package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"

	"github.com/garamsh/garam/garam-desktop/internal/botrun"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

type fakeParticipants struct {
	participant.Service
	own, fallback participant.WorkspaceKind
	kinds         []participant.KindStatus
}

func (f fakeParticipants) WorkspaceKinds(context.Context) ([]participant.KindStatus, error) {
	return f.kinds, nil
}

func (f fakeParticipants) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, WorkspaceKind: f.own}, nil
}

func (f fakeParticipants) WorkspaceDefault(context.Context) (participant.WorkspaceKind, error) {
	return f.fallback, nil
}

type fakeOrders struct {
	bottool.Board
	got []bottool.Order
	err error
}

func (f fakeOrders) Orders(context.Context, string) ([]bottool.Order, error) { return f.got, f.err }

type fakeMaterial struct {
	material.Service
	got []string
}

func (f fakeMaterial) Organizations(context.Context, string) ([]string, error) { return f.got, nil }

func TestBotStatusIsolation_ReadsTheKindTheBotNamesOrTheDefault(t *testing.T) {
	// The cases are of a PC whose daemon does not answer; the PC that
	// runs the test may have one that does.
	t.Setenv(v1alpha1.SocketEnv, filepath.Join(t.TempDir(), "absent.sock"))
	cases := []struct {
		name          string
		own, fallback participant.WorkspaceKind
		kinds         []participant.KindStatus
		want          IsolationState
	}{
		{"the default decides where the bot names none", "", participant.KindHostSandbox, nil, IsolationUnknown},
		{"a host sandbox of an unread daemon is unknown", participant.KindHostSandbox, participant.KindHostSandbox, nil, IsolationUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := NewBotStatusService(place.New(nil), fakeParticipants{own: c.own, fallback: c.fallback, kinds: c.kinds}, nil, nil, inNoRun)
			got, err := s.Isolation(context.Background(), "ada")
			if err != nil {
				t.Fatal(err)
			}
			if got.State != c.want {
				t.Fatalf("state = %q, want %q", got.State, c.want)
			}
		})
	}
}

func TestBotStatusMixed_CountsDeliveredOrdersOfEachOrganizationOnce(t *testing.T) {
	orders := []bottool.Order{
		{Maker: "a", State: "delivered"},
		{Maker: "a", State: "delivered"},
		{Maker: "b", State: "delivered"},
		{Maker: "c", State: "withdrawn"},
		{Maker: "", State: "delivered"},
	}
	s := NewBotStatusService(nil, nil, fakeOrders{got: orders}, fakeMaterial{}, inNoRun)
	got, err := s.Mixed(context.Background(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 2 || !got.Mixed {
		t.Fatalf("got %+v, want two organizations, mixed", got)
	}
	one, err := NewBotStatusService(nil, nil, fakeOrders{got: orders[:2]}, fakeMaterial{}, inNoRun).Mixed(context.Background(), "ada")
	if err != nil || one.Count != 1 || one.Mixed {
		t.Fatalf("got %+v, %v, want one organization, not mixed", one, err)
	}
}

func TestBotStatusMixed_CountsTheOrganizationsOfMailChatAndDocumentsWithThoseOfOrders(t *testing.T) {
	orders := []bottool.Order{{Maker: "a", State: "delivered"}}
	s := NewBotStatusService(nil, nil, fakeOrders{got: orders}, fakeMaterial{got: []string{"a", "b"}}, inNoRun)
	got, err := s.Mixed(context.Background(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 2 || !got.Mixed {
		t.Fatalf("got %+v, want a and b counted once each, mixed", got)
	}
	none, err := NewBotStatusService(nil, nil, fakeOrders{}, fakeMaterial{got: []string{"b"}}, inNoRun).Mixed(context.Background(), "ada")
	if err != nil || none.Count != 1 || none.Mixed {
		t.Fatalf("got %+v, %v, want the one organization of what it handled, not mixed", none, err)
	}
}

func TestBotStatusMixed_ReadsNoOrdersOfABotThatIsNoOrganizations(t *testing.T) {
	for _, err := range []error{registeredbot.ErrNotRegistered} {
		s := NewBotStatusService(nil, nil, fakeOrders{err: err}, fakeMaterial{got: []string{"b"}}, inNoRun)
		got, mixedErr := s.Mixed(context.Background(), "ada")
		if mixedErr != nil || got.Count != 1 || got.Mixed {
			t.Fatalf("got %+v, %v, want the one organization of what it handled", got, mixedErr)
		}
	}
	gone := errors.New("offline")
	if _, err := NewBotStatusService(nil, nil, fakeOrders{err: gone}, fakeMaterial{}, inNoRun).Mixed(context.Background(), "ada"); !errors.Is(err, gone) {
		t.Fatalf("err = %v, want the platform's failure", err)
	}
}

// inNoRun is a bottool.Apart that names no run.
func inNoRun(ctx context.Context, _ string, _ bool, f func(ctx context.Context) error) error {
	return f(ctx)
}

// TestBotStatusMixed_ReadsTheOrdersInARunOfTheirOwn holds that the
// bot's orders, which garam lists to the bot alone, are read in a run
// begun for it: a screen asks outside the bot's turns.
func TestBotStatusMixed_ReadsTheOrdersInARunOfTheirOwn(t *testing.T) {
	var apart []string
	orders := ordersInRun{}
	s := NewBotStatusService(nil, nil, orders, fakeMaterial{},
		func(ctx context.Context, bot string, outside bool, f func(ctx context.Context) error) error {
			apart = append(apart, fmt.Sprint(bot, " ", outside))
			return f(botrun.WithID(ctx, "run"))
		})

	got, err := s.Mixed(t.Context(), "ada")

	require.NoError(t, err)
	assert.Equal(t, 1, got.Count)
	assert.Equal(t, []string{"ada false"}, apart)
	_, err = NewBotStatusService(nil, nil, orders, fakeMaterial{}, inNoRun).Mixed(t.Context(), "ada")
	require.Error(t, err, "the control: garam refuses them outside a run")
}

// ordersInRun answers a bot's orders in a run alone.
type ordersInRun struct{ bottool.Board }

func (ordersInRun) Orders(ctx context.Context, _ string) ([]bottool.Order, error) {
	if botrun.Of(ctx) == "" {
		return nil, errors.New("the token names no run")
	}
	return []bottool.Order{{Maker: "a", State: "delivered"}}, nil
}
