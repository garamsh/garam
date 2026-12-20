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

func newOfferService(inner *offered) *RegisteredBotService {
	return NewRegisteredBotService(inner, nil,
		func(context.Context) string { return "on_this_pc" },
		// The isolation of a kind names the kind, so a test reads which
		// kind it was asked of.
		func(_ context.Context, kind participant.WorkspaceKind) string { return "isolation of " + string(kind) })
}

func TestRegisteredBotService_AnOfferWithAKindIsToldTheIsolationOfThatKind(t *testing.T) {
	inner := &offered{}
	s := newOfferService(inner)

	_, err := s.Request(t.Context(), "acme", Offer{Name: "Painter", SOUL: "Paint.", WorkspaceKind: string(participant.KindHostSandbox)})
	require.NoError(t, err)
	assert.Equal(t, "isolation of host-sandbox", inner.got.Isolation)
	assert.Equal(t, string(participant.KindHostSandbox), inner.got.WorkspaceKind)
}

func TestRegisteredBotService_AnOfferWithNoKindFollowsThePCsDefault(t *testing.T) {
	inner := &offered{}
	_, err := newOfferService(inner).Request(t.Context(), "acme", Offer{Name: "Painter", SOUL: "Paint."})
	require.NoError(t, err)
	assert.Equal(t, "on_this_pc", inner.got.Isolation)
	assert.Empty(t, inner.got.WorkspaceKind)
}
