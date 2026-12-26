package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// roomPeople is the hub's participants: the owner, a bot and a
// correspondent who stands for people outside this PC.
type roomPeople struct{}

func (roomPeople) List(context.Context) ([]participant.Participant, error) {
	return []participant.Participant{
		{ID: participant.OwnerID, Kind: participant.KindPerson, Name: "Sauce"},
		{ID: "rev", Kind: participant.KindBot, Name: "Reviewer"},
		{ID: "mail", Kind: participant.KindPerson, Name: "Outside"},
	}, nil
}

func TestCoworkRoomService_HoldsTheOwnerAndTheBotsAndNamesThem(t *testing.T) {
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	var told []app.CoworkNamed
	s := app.NewCoworkRoomService(store, roomPeople{}, func(_ string, data any) { told = append(told, data.(app.CoworkNamed)) })
	room, err := store.CreateNode(t.Context(), participant.OwnerID, document.NodeDraft{Name: "Room", Type: document.NodeChatRoom})
	require.NoError(t, err)

	_, err = s.SetCoworkRoomMembers(t.Context(), room.ID, []string{"mail"})
	require.ErrorIs(t, err, document.ErrRoomMember, "a correspondent takes no part in a room")
	r, err := s.SetCoworkRoomMembers(t.Context(), room.ID, []string{"rev"})
	require.NoError(t, err)
	assert.Equal(t, []document.RoomMember{{ID: "rev", Name: "Reviewer", Bot: true}}, r.Members)
	assert.Len(t, r.Joinable, 2)

	_, err = s.PostCoworkRoomMessage(t.Context(), room.ID, " ")
	require.ErrorIs(t, err, document.ErrRoomMessage)
	said, err := s.PostCoworkRoomMessage(t.Context(), room.ID, "hello")
	require.NoError(t, err)
	assert.Equal(t, participant.OwnerID, said.Sender)

	_, err = s.StartCoworkMeeting(t.Context(), room.ID, document.MeetingDraft{Name: "Sync", NoteTaker: "mail"})
	require.ErrorIs(t, err, document.ErrRoomMember)
	m, err := s.StartCoworkMeeting(t.Context(), room.ID, document.MeetingDraft{Name: "Sync", NoteTaker: "rev"})
	require.NoError(t, err)
	todo, err := s.AddCoworkActionItem(t.Context(), room.ID, m.ID, document.ActionItem{Name: "Ship"})
	require.NoError(t, err)
	assert.Equal(t, []app.CoworkNamed{{Node: m.Page}, {Node: todo.ID}}, told)

	r, err = s.CoworkRoom(t.Context(), room.ID)
	require.NoError(t, err)
	assert.Equal(t, "Sauce", r.Members[1].Name)
}
