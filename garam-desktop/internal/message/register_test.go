package message_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// registrar records the applications sent, or refuses them with fail.
type registrar struct {
	sent []message.Offer
	fail error
}

func (r *registrar) Register(_ context.Context, o message.Offer) error {
	if r.fail != nil {
		return r.fail
	}
	r.sent = append(r.sent, o)
	return nil
}

var painter = message.Offer{Organization: "acme", Bot: "mira", Name: "Painter", SOUL: "Paint what is asked."}

func TestAskToRegister_KeepsTheApplicationWithItsSOULAndSendsNothing(t *testing.T) {
	h := team(t)

	a, err := h.AskToRegister(t.Context(), "noor", painter)
	require.NoError(t, err)

	assert.Equal(t, []message.Choice{message.ChoiceRegister, message.ChoiceLeave}, a.Choices)
	require.NotNil(t, a.Offer)
	assert.Equal(t, painter, *a.Offer)
	open, err := h.Asks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []message.Ask{a}, open, "the SOUL is kept for the owner to read")
	assert.Empty(t, h.applications.sent, "nothing is sent before the owner answers")
}

func TestAskToRegister_RefusesAnApplicationThatNamesTooLittle(t *testing.T) {
	h := team(t)
	for _, o := range []message.Offer{
		{Bot: "mira", Name: "Painter", SOUL: "s"},
		{Organization: "acme", Name: "Painter", SOUL: "s"},
		{Organization: "acme", Bot: "mira", SOUL: "s"},
		{Organization: "acme", Bot: "mira", Name: "Painter", SOUL: "  "},
	} {
		_, err := h.AskToRegister(t.Context(), "noor", o)
		assert.ErrorIs(t, err, message.ErrOffer)
	}
}

func TestAnswerAsk_RegisterSendsTheApplicationTheOwnerRead(t *testing.T) {
	h := team(t)
	a, err := h.AskToRegister(t.Context(), "noor", painter)
	require.NoError(t, err)

	answered, err := h.AnswerAsk(t.Context(), a.ID, message.ChoiceRegister)

	require.NoError(t, err)
	assert.Equal(t, message.ChoiceRegister, answered.Choice)
	assert.Equal(t, []message.Offer{painter}, h.applications.sent)
}

func TestAnswerAsk_LeaveSendsNoApplication(t *testing.T) {
	h := team(t)
	a, err := h.AskToRegister(t.Context(), "noor", painter)
	require.NoError(t, err)

	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceLeave)

	require.NoError(t, err)
	assert.Empty(t, h.applications.sent, "the owner did not confirm it, so nothing reaches the organization")
}

func TestAnswerAsk_AnApplicationTheOrganizationRefusesKeepsTheAskOpen(t *testing.T) {
	h := team(t)
	h.applications.fail = errors.New("not a member")
	a, err := h.AskToRegister(t.Context(), "noor", painter)
	require.NoError(t, err)

	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceRegister)

	assert.ErrorContains(t, err, "not a member")
	open, err := h.Asks(t.Context())
	require.NoError(t, err)
	assert.Len(t, open, 1, "the owner can send it again")

	_, err = h.AnswerAsk(t.Context(), a.ID, message.ChoiceLeave)
	require.NoError(t, err, "or close it, as one a server with no seats never takes")
	open, err = h.Asks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, open)
}
