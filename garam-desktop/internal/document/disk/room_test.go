package disk_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
)

func TestRoom_KeepsItsLogBesideTheNodeAndPagesItsMessages(t *testing.T) {
	s, root := open(t)
	ctx := t.Context()
	create(t, s, document.NodeDraft{Name: "Ops", Type: document.NodeDrawer})
	room := create(t, s, document.NodeDraft{Parent: "Ops", Name: "Room", Type: document.NodeChatRoom})
	page := create(t, s, document.NodeDraft{Name: "Plain"})

	_, err := s.Room(ctx, page.ID)
	assert.ErrorIs(t, err, document.ErrNotRoom)
	set, err := s.SetRoomMembers(ctx, room.ID, []string{"owner", "mira", "mira"})
	require.NoError(t, err)
	assert.Equal(t, []document.RoomMember{{ID: "owner"}, {ID: "mira"}}, set.Members)

	for i := range document.RoomMessagesPerPage + 2 {
		_, err := s.PostRoomMessage(ctx, room.ID, "owner", "line "+strconv.Itoa(i))
		require.NoError(t, err)
	}
	_, err = s.PostRoomMessage(ctx, room.ID, "theo", "hello")
	require.NoError(t, err)
	log, err := os.ReadFile(filepath.Join(root, room.ID+".log.cw"))
	require.NoError(t, err, "the log is a sealed file of the room's ID")
	assert.NotContains(t, string(log), "hello")

	latest, err := s.RoomMessages(ctx, room.ID, "")
	require.NoError(t, err)
	require.Len(t, latest.Messages, document.RoomMessagesPerPage)
	assert.Equal(t, "hello", latest.Messages[len(latest.Messages)-1].Body)
	older, err := s.RoomMessages(ctx, room.ID, latest.Next)
	require.NoError(t, err)
	require.Len(t, older.Messages, 3)
	assert.Equal(t, "line 0", older.Messages[0].Body)
	assert.Empty(t, older.Next)
	_, err = s.RoomMessages(ctx, room.ID, "x")
	assert.ErrorIs(t, err, document.ErrRoomCursor)

	moved, err := s.MoveNode(ctx, "owner", room.ID, document.NodeMove{Name: "Moved"})
	require.NoError(t, err)
	after, err := s.Room(ctx, moved.ID)
	require.NoError(t, err)
	assert.Len(t, after.Members, 3, "who wrote joined, and a move carries the log")

	_, err = s.TrashNode(ctx, "owner", room.ID)
	require.NoError(t, err)
	_, err = s.PostRoomMessage(ctx, room.ID, "owner", "late")
	assert.ErrorIs(t, err, document.ErrReserved)
	require.NoError(t, s.PurgeNode(ctx, room.ID))
	_, err = os.Stat(filepath.Join(root, ".trash", "Moved"))
	assert.ErrorIs(t, err, os.ErrNotExist, "purging deletes the log")
}

func TestRoom_HoldsOneMeetingWhosePageKeepsTheNotesAndActionItems(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	create(t, s, document.NodeDraft{Name: "Meetings", Type: document.NodeDrawer})
	room := create(t, s, document.NodeDraft{Name: "Room", Type: document.NodeChatRoom})

	notes := "## Notes\n"
	m, err := s.StartMeeting(ctx, "owner", room.ID, document.MeetingDraft{
		Name: "Weekly sync", Parent: ptr("Meetings"), Body: &notes, NoteTaker: "reviewer",
	})
	require.NoError(t, err)
	assert.Equal(t, "Meetings/Weekly sync", m.PagePath)
	_, err = s.StartMeeting(ctx, "owner", room.ID, document.MeetingDraft{Name: "Again"})
	assert.ErrorIs(t, err, document.ErrMeetingLive)

	live, err := s.Room(ctx, room.ID)
	require.NoError(t, err)
	require.NotNil(t, live.Live)
	assert.Equal(t, "reviewer", live.Live.NoteTaker)
	assert.Equal(t, []document.RoomMember{{ID: "owner"}, {ID: "reviewer"}}, live.Members)

	todo, err := s.AddActionItem(ctx, "owner", room.ID, m.ID, document.ActionItem{Name: "Check the copy"})
	require.NoError(t, err)
	assert.Equal(t, document.NodeTodo, todo.Type)
	assert.Equal(t, "Meetings/Check the copy", todo.Path)
	notesPage, err := s.Node(ctx, m.Page)
	require.NoError(t, err)
	assert.Equal(t, "## Notes\n- [ ] [Check the copy](node:"+todo.ID+")\n", notesPage.Body)

	ended, err := s.EndMeeting(ctx, room.ID, m.ID)
	require.NoError(t, err)
	require.NotNil(t, ended.EndedAt)
	_, err = s.EndMeeting(ctx, room.ID, m.ID)
	assert.ErrorIs(t, err, document.ErrMeetingEnded)
	_, err = s.EndMeeting(ctx, room.ID, "none")
	assert.ErrorIs(t, err, document.ErrNoMeeting)

	next, err := s.StartMeeting(ctx, "owner", room.ID, document.MeetingDraft{Name: "Next"})
	require.NoError(t, err)
	assert.Equal(t, "Next", next.PagePath, "the room's own drawer holds the page by default")
	all, err := s.Room(ctx, room.ID)
	require.NoError(t, err)
	require.Len(t, all.Meetings, 2)
	assert.Equal(t, next.ID, all.Meetings[0].ID, "the meeting on now comes first")
}
