package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/errorx"
)

type ownerAndBots struct{}

func (p ownerAndBots) List(ctx context.Context) ([]participant.Participant, error) {
	owner, _ := p.Resolve(ctx, participant.OwnerID)
	bot, _ := p.Resolve(ctx, "rev")
	return []participant.Participant{owner, bot}, nil
}

func (ownerAndBots) Resolve(_ context.Context, id string) (participant.Participant, error) {
	kind := participant.KindBot
	if id == participant.OwnerID {
		kind = participant.KindPerson
	}
	return participant.Participant{ID: id, Kind: kind, Name: id}, nil
}

type everyChat struct{}

func (everyChat) ReadsChat(context.Context, string, string) (bool, error) { return true, nil }

func TestCoworkUnsentService_RefusesADraftThatNamesNoPage(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	s := app.NewCoworkUnsentService(store.Unsent())

	err = s.KeepDraft("", []byte(`{"id":"d"}`))

	assert.Equal(t, errorx.KindInvalidArgument, errorx.KindOf(err))
}

// A locked personal Cowork holds nothing for a chat to show.
func TestMessageService_ALockedCoworkHoldsNoTaskAndNoComment(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{Shut: true}, time.Now)
	require.NoError(t, err)
	held := app.WithHeldTasks(app.NewMessageService(nil), bottool.NewHeldTasks(store, bottool.Coworks{}, nil, nil, time.Now))

	heldTasks, err := held.HeldTasks(t.Context())
	require.NoError(t, err)
	assert.Empty(t, heldTasks)
	heldComments, err := held.HeldComments(t.Context())
	require.NoError(t, err)
	assert.Empty(t, heldComments)
}
