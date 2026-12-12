package app

import (
	"context"
	"testing"

	"github.com/garamsh/garam/garam-desktop/internal/material"
	"github.com/garamsh/garam/garam-desktop/internal/order"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/place"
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
	order.Service
	got []order.Order
}

func (f fakeOrders) Orders(context.Context, string) ([]order.Order, error) { return f.got, nil }

type fakeMaterial struct {
	material.Service
	got []string
}

func (f fakeMaterial) Organizations(context.Context, string) ([]string, error) { return f.got, nil }

func TestBotStatusIsolation_ReadsTheKindTheBotNamesOrTheDefault(t *testing.T) {
	cases := []struct {
		name          string
		own, fallback participant.WorkspaceKind
		kinds         []participant.KindStatus
		want          IsolationState
	}{
		{"a microVM is isolated", participant.KindMvmd, participant.KindHostSandbox, []participant.KindStatus{{Kind: participant.KindMvmd, Ready: true}}, IsolationIsolated},
		{"the default decides where the bot names none", "", participant.KindMvmd, []participant.KindStatus{{Kind: participant.KindMvmd, Ready: true}}, IsolationIsolated},
		{"a container shares the kernel", participant.KindContainer, participant.KindMvmd, nil, IsolationAsIs},
		{"a host sandbox of an unread daemon is unknown", participant.KindHostSandbox, participant.KindMvmd, nil, IsolationUnknown},
		{"a microVM the PC cannot run is not vouched for", participant.KindMvmd, participant.KindHostSandbox, []participant.KindStatus{{Kind: participant.KindMvmd}}, IsolationUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := NewBotStatusService(place.New(nil), fakeParticipants{own: c.own, fallback: c.fallback, kinds: c.kinds}, nil, nil)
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
	orders := []order.Order{
		{Organization: "a", State: order.StateDelivered},
		{Organization: "a", State: order.StateDelivered},
		{Organization: "b", State: order.StateDelivered},
		{Organization: "c", State: order.StateWithdrawn},
		{Organization: "", State: order.StateDelivered},
	}
	s := NewBotStatusService(nil, nil, fakeOrders{got: orders}, fakeMaterial{})
	got, err := s.Mixed(context.Background(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 2 || !got.Mixed {
		t.Fatalf("got %+v, want two organizations, mixed", got)
	}
	one, err := NewBotStatusService(nil, nil, fakeOrders{got: orders[:2]}, fakeMaterial{}).Mixed(context.Background(), "ada")
	if err != nil || one.Count != 1 || one.Mixed {
		t.Fatalf("got %+v, %v, want one organization, not mixed", one, err)
	}
}

func TestBotStatusMixed_CountsTheOrganizationsOfMailChatAndDocumentsWithThoseOfOrders(t *testing.T) {
	orders := []order.Order{{Organization: "a", State: order.StateDelivered}}
	s := NewBotStatusService(nil, nil, fakeOrders{got: orders}, fakeMaterial{got: []string{"a", "b"}})
	got, err := s.Mixed(context.Background(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	if got.Count != 2 || !got.Mixed {
		t.Fatalf("got %+v, want a and b counted once each, mixed", got)
	}
	none, err := NewBotStatusService(nil, nil, fakeOrders{}, fakeMaterial{got: []string{"b"}}).Mixed(context.Background(), "ada")
	if err != nil || none.Count != 1 || none.Mixed {
		t.Fatalf("got %+v, %v, want the one organization of what it handled, not mixed", none, err)
	}
}
