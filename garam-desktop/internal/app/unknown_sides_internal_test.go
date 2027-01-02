package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/place"
)

// heldSides is a daemon's side Bots and what was asked of it.
type heldSides struct {
	sides []place.Side
	did   []string
}

func (h *heldSides) Sides(context.Context) ([]place.Side, error) {
	return append([]place.Side(nil), h.sides...), nil
}

func (h *heldSides) Describe(context.Context, string) (place.Described, error) {
	return place.Described{}, nil
}

func (h *heldSides) StopSide(_ context.Context, name string) (place.Described, error) {
	h.did = append(h.did, "stop "+name)
	return place.Described{}, nil
}

func (h *heldSides) DeleteSideWith(_ context.Context, name string, r place.FolderRemoval) error {
	if !r.Permanent {
		return place.ErrTrashUnavailable
	}
	h.did = append(h.did, "delete "+name)
	return nil
}

// A side Bot that no record has is the owner's to see, stop and delete,
// and one that a record has, of a worker or of a chat, is neither shown
// nor touched.
func TestUnknownSides_AreThoseNoRecordHas(t *testing.T) {
	daemon := &heldSides{sides: []place.Side{
		{Name: "chat", Of: "scout", Kind: place.SideChat},
		{Name: "errand", Of: "scout", Kind: place.SideErrand},
		{Name: "lost", Of: "scout", Kind: place.SideWorker},
		{Name: "worker", Of: "scout", Kind: place.SideWorker},
	}}
	s := NewUnknownSideService(daemon,
		func(context.Context) ([]string, error) { return []string{"worker"}, nil },
		func(context.Context) ([]string, error) { return []string{"chat"}, nil })

	unknown, err := s.UnknownSides(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []UnknownSide{{Name: "lost", Bot: "scout", Running: true}}, unknown)

	for _, name := range []string{"worker", "chat", "errand", "scout"} {
		assert.ErrorIs(t, s.StopUnknownSide(t.Context(), name), ErrSideKnown, name)
		_, err := s.DeleteUnknownSide(t.Context(), name, true)
		assert.ErrorIs(t, err, ErrSideKnown, name)
	}
	assert.Empty(t, daemon.did)

	require.NoError(t, s.StopUnknownSide(t.Context(), "lost"))
	answer, err := s.DeleteUnknownSide(t.Context(), "lost", false)
	require.NoError(t, err)
	assert.True(t, answer.TrashUnavailable)
	_, err = s.DeleteUnknownSide(t.Context(), "lost", true)
	require.NoError(t, err)
	assert.Equal(t, []string{"stop lost", "delete lost"}, daemon.did)
}

func TestChatSides_NamesTheBotOfEachFurtherChat(t *testing.T) {
	bots := func(context.Context) ([]place.Bot, error) {
		return []place.Bot{{Name: "scout"}, {Name: "rest"}}, nil
	}
	off := errors.New("the chats cannot be read")
	var unread error
	records := ChatSides(bots, func(_ context.Context, bot string) ([]message.Chat, error) {
		return []message.Chat{{ID: bot, First: true}, {ID: "c", SideBot: "chat-" + bot}}, unread
	})

	names, err := records(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"chat-scout", "chat-rest"}, names)

	unread = off
	_, err = records(t.Context())
	assert.ErrorIs(t, err, off, "a side bot is not unknown for want of a read")
}
