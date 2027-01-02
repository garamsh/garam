package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/account"
	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/presence"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// inHand is a hub whose bot has one task in hand and may have asked
// for permissions.
type inHand struct {
	message.Service
	task     message.Message
	none     bool
	requests []message.Request
}

func (h inHand) InHandMessages(context.Context, string) ([]message.Message, error) {
	if h.none {
		return nil, nil
	}
	return []message.Message{h.task}, nil
}

func (h inHand) Held(context.Context) ([]message.Message, error)     { return nil, nil }
func (h inHand) Asks(context.Context) ([]message.Ask, error)         { return nil, nil }
func (h inHand) Requests(context.Context) ([]message.Request, error) { return h.requests, nil }

func TestPresenceWork_InHand(t *testing.T) {
	sent := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	mail := message.Message{Sender: "acme", SentAt: sent, ForOrganization: true}
	asked := func(at time.Time) []message.Request {
		return []message.Request{{Principal: "seat", State: message.RequestOpen, AskedAt: at}}
	}
	tests := []struct {
		name string
		hub  inHand
		want presence.Task
	}{
		{"mail from the organization", inHand{task: mail}, presence.Task{}},
		{"the owner's chat", inHand{task: message.Message{Sender: participant.OwnerID, Own: true}}, presence.Task{Owners: true}},
		{"the owner's automation", inHand{task: message.Message{Sender: participant.OwnerID, Automation: "a1"}}, presence.Task{Owners: true}},
		{"the wake of a meeting of the owner's", inHand{task: message.Message{Sender: participant.OwnerID}}, presence.Task{Owners: true}},
		{"another bot's message", inHand{task: message.Message{Sender: "mira"}}, presence.Task{Owners: true}},
		{"the owner's Check tasks now", inHand{task: message.Message{Sender: participant.OwnerID, ForOrganization: true}}, presence.Task{}},
		{"no task the hub keeps", inHand{none: true}, presence.Task{Owners: true}},
		{"a permission asked in the task", inHand{task: mail, requests: asked(sent.Add(time.Minute))}, presence.Task{Waiting: true}},
		{"a permission left open from before it", inHand{task: mail, requests: asked(sent.Add(-time.Minute))}, presence.Task{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := app.NewPresenceWork(tt.hub, nil).InHand(t.Context(), "seat")

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// drafts keeps what the app sends through the hub.
type drafts struct {
	message.Service
	sent []message.Draft
}

func (d *drafts) Send(_ context.Context, draft message.Draft) (message.Message, error) {
	d.sent = append(d.sent, draft)
	return message.Message{}, nil
}

// Of what the app sends as the owner, Check tasks now alone asks for an
// organization's work.
func TestMessageService_CheckTasksAsksForTheOrganizationsWorkAndAChatDoesNot(t *testing.T) {
	hub := &drafts{}
	s := app.NewMessageService(hub)

	_, err := s.CheckTasks(t.Context(), "seat", "look at your tasks")
	require.NoError(t, err)
	_, err = s.SendMessage(t.Context(), "seat", "summarize the release", "")
	require.NoError(t, err)

	require.Len(t, hub.sent, 2)
	assert.True(t, hub.sent[0].ForOrganization)
	assert.False(t, hub.sent[1].ForOrganization)
}

// presenceSources is this PC's registrations and garam's personal bots.
type presenceSources struct {
	registrations []registeredbot.Registration
	personal      []account.PersonalBot
}

func (l presenceSources) List(context.Context) ([]registeredbot.Registration, error) {
	return l.registrations, nil
}

func (l presenceSources) PersonalBots(context.Context) ([]account.PersonalBot, error) {
	return l.personal, nil
}

func TestPresenceRoster_NamesARegisteredBotByItsOrganizationAlone(t *testing.T) {
	parts := presenceSources{
		registrations: []registeredbot.Registration{
			{Organization: "acme", Slug: "reg-1", Bot: "seat", State: registeredbot.StateActive},
			{Organization: "acme", Slug: "reg-2", Bot: "gone", State: registeredbot.StateEnded},
		},
		personal: []account.PersonalBot{
			{Name: "seat", GRN: "grn:root/iam/bot/a"},
			{Name: "gone", GRN: "grn:root/iam/bot/b"},
			{Name: "mine", GRN: "grn:root/iam/bot/c", Off: true},
		},
	}

	got, err := app.NewPresenceRoster(parts, parts, &app.PersonalRemovals{}).Members(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []presence.Member{
		{Name: "seat", GRN: "grn:acme/iam/bot/reg-1", Registered: true},
		{Name: "mine", GRN: "grn:root/iam/bot/c", Off: true},
	}, got)
}
