package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

// asking records the application a bot asked the owner to send.
type asking struct {
	message.Service
	bot   string
	offer message.Offer
}

func (a *asking) AskToRegister(_ context.Context, bot string, o message.Offer) (message.Ask, error) {
	a.bot, a.offer = bot, o
	return message.Ask{ID: "a1", Offer: &o}, nil
}

type joined []string

func (j joined) IDs(context.Context) ([]string, error) { return j, nil }

// standing answers the bots registered with an organization.
type standing map[string]bool

func (s standing) Standing(_ context.Context, bot string) (string, registeredbot.State, bool, error) {
	return "acme", registeredbot.StateActive, s[bot], nil
}

type souls map[string]string

func (s souls) Describe(_ context.Context, name string) (place.Described, error) {
	return place.Described{Name: name, Settings: place.Settings{Definition: place.Definition{Soul: s[name]}}}, nil
}

func applications(messages *asking) applicationAsks {
	return applicationAsks{
		messages: messages, organizations: joined{"acme"},
		registered: registeredBots{standing{"scribe": true}}, souls: souls{"mira": "Paint what is asked."},
	}
}

func TestApplicationAsks_AskTheOwnerWithTheBotsOwnSOUL(t *testing.T) {
	messages := &asking{}

	_, err := applications(messages).Ask(t.Context(), "noor", "acme", "mira", "Painter", "")

	require.NoError(t, err)
	assert.Equal(t, "noor", messages.bot, "the ask is the calling bot's")
	assert.Equal(t, message.Offer{Organization: "acme", Bot: "mira", Name: "Painter", SOUL: "Paint what is asked."}, messages.offer)
}

func TestApplicationAsks_RefuseAnOrganizationNotJoinedAndABotNotTheOwners(t *testing.T) {
	messages := &asking{}

	_, err := applications(messages).Ask(t.Context(), "noor", "beta", "mira", "Painter", "")
	assert.ErrorIs(t, err, errNotJoined)
	_, err = applications(messages).Ask(t.Context(), "noor", "acme", "scribe", "Scribe", "")
	assert.ErrorIs(t, err, errNotOwn)
	assert.Empty(t, messages.bot, "no ask was made")
}

// offering records the applications the registered bots' service was
// asked to send.
type offering struct {
	registeredbot.Service
	org  string
	sent registeredbot.Application
}

func (o *offering) Apply(_ context.Context, org string, a registeredbot.Application) error {
	o.org, o.sent = org, a
	return nil
}

func TestApplications_SendTheConfirmedApplicationForANewSeat(t *testing.T) {
	var a Applications
	require.Error(t, a.Register(t.Context(), message.Offer{Organization: "acme", Name: "Painter", SOUL: "Paint."}),
		"nothing is sent before the page's service is given")
	inner := &offering{}
	a.Through(NewRegisteredBotService(inner, nil, func(context.Context) string { return "on_this_pc" }, nil))

	require.NoError(t, a.Register(t.Context(), message.Offer{Organization: "acme", Bot: "mira", Name: "Painter", SOUL: "Paint."}))

	assert.Equal(t, "acme", inner.org)
	assert.Equal(t, registeredbot.Application{Name: "Painter", Instructions: "Paint."}, inner.sent)
}

func TestApplicationAsks_AskWithTheInstructionsTheBotWrote(t *testing.T) {
	messages := &asking{}

	_, err := applications(messages).Ask(t.Context(), "noor", "acme", "mira", "Painter", "Review the sketches.")

	require.NoError(t, err)
	assert.Equal(t, "Review the sketches.", messages.offer.SOUL)
}
