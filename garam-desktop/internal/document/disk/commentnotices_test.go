package disk_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

const toOwner = "[@Me](person:" + participant.OwnerID + ")"

// told is the kinds of who's notices, by the comment each names.
func told(t *testing.T, s *disk.Store, who string) map[string]string {
	t.Helper()
	list, err := s.CommentNotices(t.Context(), who)
	require.NoError(t, err)
	out := map[string]string{}
	for _, n := range list {
		require.NotContains(t, out, n.Comment, "one notice for each comment and person")
		out[n.Comment] = n.Kind
	}
	return out
}

func saidBy(t *testing.T, s *disk.Store, author, page string, d document.CommentDraft) document.Comment {
	t.Helper()
	out, err := s.AddComment(t.Context(), author, page, d)
	require.NoError(t, err)
	return out
}

func reworded(t *testing.T, s *disk.Store, author, page, id, body string) {
	t.Helper()
	_, err := s.ChangeComment(t.Context(), author, page, id, document.CommentChange{Body: &body})
	require.NoError(t, err)
}

func opened(t *testing.T) (*disk.Store, string) {
	t.Helper()
	s, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, time.Now)
	require.NoError(t, err)
	return s, written(t, s, "the pelican lands at dawn").ID
}

// anyone resolves every ID as a participant of that name.
type anyone struct{}

func (anyone) Resolve(_ context.Context, id string) (participant.Participant, error) {
	return participant.Participant{ID: id, Name: id}, nil
}

func TestAReplyTellsWhoeverWroteThereAndAMentionInItTellsAsOne(t *testing.T) {
	s, page := opened(t)
	first := said(t, s, page, document.CommentDraft{Body: "which quay?"})
	require.Empty(t, told(t, s, participant.OwnerID), "nobody is told of their own words")

	east := saidBy(t, s, "bot-a", page, document.CommentDraft{Body: "the east one", Thread: first.ID})
	north := saidBy(t, s, "bot-b", page, document.CommentDraft{Body: toOwner + " north", Thread: first.ID})

	assert.Equal(t, map[string]string{
		east.ID: document.NoticeReplied, north.ID: document.NoticeMentioned,
	}, told(t, s, participant.OwnerID))
	assert.Equal(t, map[string]string{north.ID: document.NoticeReplied}, told(t, s, "bot-a"))
	assert.Empty(t, told(t, s, "bot-b"))

	list, err := s.CommentNotices(t.Context(), "bot-a")
	require.NoError(t, err)
	assert.Equal(t, first.ID, list[0].Thread)
	assert.Equal(t, page, list[0].Page)
	assert.Equal(t, "bot-b", list[0].By.ID)
}

func TestChangingACommentTellsTheNewlyMentionedAndTakesBackFromTheDropped(t *testing.T) {
	s, page := opened(t)
	first := saidBy(t, s, "bot-a", page, document.CommentDraft{Body: toOwner + " look"})
	reply := saidBy(t, s, "bot-b", page, document.CommentDraft{Body: toOwner + " [@A](person:bot-a)", Thread: first.ID})
	require.Equal(t, document.NoticeMentioned, told(t, s, "bot-a")[reply.ID])

	reworded(t, s, "bot-a", page, first.ID, "[@C](person:bot-c) look")
	reworded(t, s, "bot-b", page, reply.ID, "never mind")

	assert.Equal(t, map[string]string{first.ID: document.NoticeMentioned}, told(t, s, "bot-c"))
	// The owner wrote nowhere there, so nothing stays.
	assert.Empty(t, told(t, s, participant.OwnerID))
	// bot-a did, so the reply still tells them.
	assert.Equal(t, map[string]string{reply.ID: document.NoticeReplied}, told(t, s, "bot-a"))
}

func TestResolvingTellsNobodyAndDeletingACommentTakesItsNoticesAway(t *testing.T) {
	s, page := opened(t)
	first := said(t, s, page, document.CommentDraft{Body: "which quay?"})
	reply := saidBy(t, s, "bot-a", page, document.CommentDraft{Body: "east", Thread: first.ID})
	resolved := true
	_, err := s.ChangeComment(t.Context(), participant.OwnerID, page, first.ID, document.CommentChange{Resolved: &resolved})
	require.NoError(t, err)
	require.Empty(t, told(t, s, "bot-a"))
	require.NotEmpty(t, told(t, s, participant.OwnerID))

	require.NoError(t, s.DeleteComment(t.Context(), "bot-a", page, reply.ID))

	assert.Empty(t, told(t, s, participant.OwnerID))
}

func TestACommentNoticeIsListedWithTheTasksOnesAndReadForGood(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "cowork")
	ring := &pagetest.Keyring{}
	s, err := disk.Open(ctx, root, ring, time.Now)
	require.NoError(t, err)
	p := written(t, s, "the pelican lands at dawn")
	said(t, s, p.ID, document.CommentDraft{Body: "[@A](person:bot-a) which quay?"})
	tasks := document.NewTaskService(s, anyone{}, nil, time.Now)

	list, err := tasks.Notices(ctx, "bot-a")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.False(t, list[0].Read)
	require.NoError(t, tasks.ReadNotices(ctx, "bot-a", []string{list[0].ID}, ""))

	again, err := disk.Open(ctx, root, ring, time.Now)
	require.NoError(t, err)
	list, err = again.CommentNotices(ctx, "bot-a")
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.True(t, list[0].Read)
}
