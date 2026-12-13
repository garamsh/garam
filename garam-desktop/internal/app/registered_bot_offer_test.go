package app

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/registeredbot"
)

type offered struct {
	registeredbot.Service
	got registeredbot.Offer
}

func (o *offered) Request(_ context.Context, _ string, offer registeredbot.Offer) (registeredbot.Registration, error) {
	o.got = offer
	return registeredbot.Registration{}, nil
}

func (o *offered) Answer(_ context.Context, _ string, offer registeredbot.Offer) (registeredbot.Registration, error) {
	o.got = offer
	return registeredbot.Registration{}, nil
}

func newOfferService(inner *offered) *RegisteredBotService {
	return NewRegisteredBotService(inner, nil,
		func(context.Context) string { return "on_this_pc" },
		func(_ context.Context, kind participant.WorkspaceKind) string {
			if kind == participant.KindMvmd {
				return "isolated"
			}
			return "on_this_pc"
		})
}

func TestRegisteredBotService_AnOfferWithAKindIsToldTheIsolationOfThatKind(t *testing.T) {
	inner := &offered{}
	s := newOfferService(inner)

	_, err := s.Request(t.Context(), "acme", Offer{Name: "Painter", SOUL: "Paint.", WorkspaceKind: string(participant.KindMvmd)})
	require.NoError(t, err)
	assert.Equal(t, "isolated", inner.got.Isolation)
	assert.Equal(t, string(participant.KindMvmd), inner.got.WorkspaceKind)

	_, err = s.Answer(t.Context(), "r1", Offer{Name: "Painter", SOUL: "Paint.", WorkspaceKind: string(participant.KindMvmd)})
	require.NoError(t, err)
	assert.Equal(t, "isolated", inner.got.Isolation)
}

func TestRegisteredBotService_AnOfferWithNoKindFollowsThePCsDefault(t *testing.T) {
	inner := &offered{}
	_, err := newOfferService(inner).Request(t.Context(), "acme", Offer{Name: "Painter", SOUL: "Paint."})
	require.NoError(t, err)
	assert.Equal(t, "on_this_pc", inner.got.Isolation)
	assert.Empty(t, inner.got.WorkspaceKind)
}
