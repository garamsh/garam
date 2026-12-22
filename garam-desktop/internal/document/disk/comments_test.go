package disk_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/lib/cowork"
)

// written makes a personal page holding body.
func written(t *testing.T, s *disk.Store, body string) document.CoworkPage {
	t.Helper()
	p, err := s.CreatePage(t.Context(), participant.OwnerID, "", "")
	require.NoError(t, err)
	return rewritten(t, s, p, body)
}

func rewritten(t *testing.T, s *disk.Store, p document.CoworkPage, body string) document.CoworkPage {
	t.Helper()
	out, err := s.ChangePage(t.Context(), participant.OwnerID, p.ID, document.CoworkPageEdit{Body: &body, Version: p.Version})
	require.NoError(t, err)
	return out
}

func said(t *testing.T, s *disk.Store, page string, d document.CommentDraft) document.Comment {
	t.Helper()
	out, err := s.AddComment(t.Context(), participant.OwnerID, page, d)
	require.NoError(t, err)
	return out
}

func on(quote string) *document.CommentPlaceDraft {
	return &document.CommentPlaceDraft{Quote: quote}
}

// wordsAt is the words the page's one open conversation is on now, ""
// where the place is lost.
func wordsAt(t *testing.T, s *disk.Store, page string) string {
	t.Helper()
	list, err := s.Conversations(t.Context(), page, document.CommentQuery{})
	require.NoError(t, err)
	require.Len(t, list.Threads, 1)
	at := list.Threads[0].Place
	require.NotNil(t, at)
	if at.Start == nil {
		return ""
	}
	p, err := s.Page(t.Context(), page)
	require.NoError(t, err)
	// The bodies of these tests are ASCII, so units are bytes.
	return (*p.Body)[*at.Start:*at.End]
}

func TestAPersonalCommentIsSealedAndOutlivesTheApp(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "cowork")
	ring := &pagetest.Keyring{}
	s, err := disk.Open(ctx, root, ring, time.Now)
	require.NoError(t, err)
	p := written(t, s, "the pelican lands at dawn")
	said(t, s, p.ID, document.CommentDraft{Body: "which quay, walrus?", Place: on("pelican")})

	for _, word := range []string{"pelican", "walrus", "quay"} {
		assert.Empty(t, plaintextIn(t, filepath.Dir(root), word), "a file holds %q", word)
	}
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.Contains(t, names, p.ID+".comments.cw", "the comments are a file named by the page alone")

	again, err := disk.Open(ctx, root, ring, time.Now)
	require.NoError(t, err)
	list, err := again.Conversations(ctx, p.ID, document.CommentQuery{})
	require.NoError(t, err)
	require.Len(t, list.Comments, 1)
	assert.Equal(t, "which quay, walrus?", list.Comments[0].Body)
	assert.Equal(t, "pelican", wordsAt(t, again, p.ID))
	got, err := again.Page(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, got.CommentsState.Open)

	require.NoError(t, again.TrashPage(ctx, participant.OwnerID, p.ID))
	require.NoError(t, again.PurgePage(ctx, p.ID))
	assert.NoFileExists(t, filepath.Join(root, p.ID+".comments.cw"), "the page takes its comments with it")
}

func TestWithoutAKeychainACommentIsInMemoryAlone(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cowork")
	s, err := disk.Open(t.Context(), root, &pagetest.Keyring{Down: true}, time.Now)
	require.NoError(t, err)
	p := written(t, s, "the pelican lands at dawn")
	said(t, s, p.ID, document.CommentDraft{Body: "which quay?", Place: on("pelican")})

	assert.Equal(t, "pelican", wordsAt(t, s, p.ID))
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing is written")
}

func TestACommentsPlaceFollowsTheWords(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	body := "Alpha.\nThe pelican lands.\nOmega."
	p := written(t, s, body)
	said(t, s, p.ID, document.CommentDraft{Body: "note", Place: on("pelican lands")})
	first := p.Version

	p = rewritten(t, s, p, "New line.\nAlpha.\nThe pelican lands.\nOmega.")
	assert.Equal(t, "pelican lands", wordsAt(t, s, p.ID), "words put before move it")

	p = rewritten(t, s, p, "New line.\nAlpha.\nThe pelican often lands.\nOmega.")
	assert.Equal(t, "pelican often lands", wordsAt(t, s, p.ID), "words put inside stay in")

	p, err := s.RevertPage(ctx, participant.OwnerID, p.ID, first, false)
	require.NoError(t, err)
	assert.Equal(t, "pelican lands", wordsAt(t, s, p.ID), "a revert brings the place back")

	p = rewritten(t, s, p, "Alpha.\nOmega.")
	assert.Empty(t, wordsAt(t, s, p.ID), "deleted words lose the place")
	list, err := s.Conversations(ctx, p.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Equal(t, "pelican lands", list.Threads[0].Place.Quote, "the conversation keeps its quote")
}

func TestAPlaceIsPinnedWhereTheWriterSawIt(t *testing.T) {
	s, _ := open(t)
	p := written(t, s, "cat dog cat")
	at := 8
	seen := p.Version
	rewritten(t, s, p, "a longer start: cat dog cat")

	said(t, s, p.ID, document.CommentDraft{Body: "note", Place: &document.CommentPlaceDraft{
		Quote: "cat", At: &at, Version: seen,
	}})

	list, err := s.Conversations(t.Context(), p.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Equal(t, 24, *list.Threads[0].Place.Start, "the second cat, carried from the version shown")

	_, err = s.AddComment(t.Context(), participant.OwnerID, p.ID, document.CommentDraft{Body: "x", Place: on("zebra")})
	require.ErrorIs(t, err, document.ErrPlaceGone)
	_, err = s.AddComment(t.Context(), participant.OwnerID, p.ID, document.CommentDraft{Body: "x", Place: on("cat")})
	require.ErrorIs(t, err, cowork.ErrPlaceRepeated)
}

func TestAConversationKeepsThePlatformsRules(t *testing.T) {
	ctx := t.Context()
	s, _ := open(t)
	p := written(t, s, "words")
	first := said(t, s, p.ID, document.CommentDraft{Body: "question"})
	reply, err := s.AddComment(ctx, "bot-1", p.ID, document.CommentDraft{Body: "answer", Thread: first.ID})
	require.NoError(t, err)
	assert.True(t, reply.Bot)
	body := "changed"

	_, err = s.ChangeComment(ctx, "bot-1", p.ID, first.ID, document.CommentChange{Body: &body})
	require.ErrorIs(t, err, document.ErrCommentAuthor, "a comment is its writer's to change")
	require.ErrorIs(t, s.DeleteComment(ctx, "bot-1", p.ID, first.ID), document.ErrCommentAuthor)
	_, err = s.ChangeComment(ctx, participant.OwnerID, p.ID, reply.ID, document.CommentChange{Resolved: ptr(true)})
	require.ErrorIs(t, err, document.ErrThread, "a reply began no conversation")

	_, err = s.ChangeComment(ctx, participant.OwnerID, p.ID, first.ID, document.CommentChange{Resolved: ptr(true)})
	require.NoError(t, err)
	_, err = s.AddComment(ctx, participant.OwnerID, p.ID, document.CommentDraft{Body: "more", Thread: first.ID})
	require.ErrorIs(t, err, document.ErrThreadResolved)
	open, err := s.Conversations(ctx, p.ID, document.CommentQuery{})
	require.NoError(t, err)
	assert.Empty(t, open.Threads)
	resolved, err := s.Conversations(ctx, p.ID, document.CommentQuery{Resolved: true})
	require.NoError(t, err)
	require.Len(t, resolved.Threads, 1)
	assert.Equal(t, 2, resolved.Threads[0].Count)

	require.NoError(t, s.DeleteComment(ctx, participant.OwnerID, p.ID, first.ID))
	resolved, err = s.Conversations(ctx, p.ID, document.CommentQuery{Resolved: true})
	require.NoError(t, err)
	require.Len(t, resolved.Threads, 1, "a first comment with replies stays, empty")
	assert.True(t, resolved.Threads[0].First.Deleted)
	assert.Empty(t, resolved.Threads[0].First.Body)
	require.NoError(t, s.DeleteComment(ctx, participant.OwnerID, p.ID, reply.ID), "the owner deletes any")
	resolved, err = s.Conversations(ctx, p.ID, document.CommentQuery{Resolved: true})
	require.NoError(t, err)
	assert.Empty(t, resolved.Threads)

	for range cowork.MaxThreads {
		said(t, s, p.ID, document.CommentDraft{Body: "one more"})
	}
	_, err = s.AddComment(ctx, participant.OwnerID, p.ID, document.CommentDraft{Body: "one too many"})
	require.ErrorIs(t, err, document.ErrThreads)
}

func TestComingHomeDropsNoCommentOfEitherSide(t *testing.T) {
	s, _ := open(t)
	id := written(t, s, "body").ID
	at := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	said := func(id, body string) document.Comment {
		at = at.Add(time.Minute)
		return document.Comment{ID: id, Author: participant.OwnerID, Body: body, At: at}
	}
	home := func(comments ...document.Comment) {
		require.NoError(t, s.BringHome(t.Context(), id, "body", []document.CopiedThread{
			{Thread: document.CommentThread{ID: "c1", LastAt: at}, Comments: comments},
		}))
		require.NoError(t, s.CopyGone(t.Context(), id))
	}
	first := said("c1", "first")
	early := said("c2", "as it was")
	home(first, early)
	_, err := s.AddComment(t.Context(), participant.OwnerID, id, document.CommentDraft{Body: "written here", Thread: "c1"})
	require.NoError(t, err)
	edited := early
	edited.Body, edited.EditedAt = "as bob left it", ptr(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))

	home(first, edited, said("c3", "written there"))

	list, err := s.Conversations(t.Context(), id, document.CommentQuery{})
	require.NoError(t, err)
	require.Len(t, list.Threads, 1)
	var words []string
	for _, m := range list.Comments {
		words = append(words, m.Body)
	}
	assert.ElementsMatch(t, []string{"first", "as bob left it", "written here", "written there"}, words)
	assert.Equal(t, "c1", list.Comments[0].ID)
}

func TestReopeningStopsAtTheOpenConversationsAPageHolds(t *testing.T) {
	s, _ := open(t)
	id := written(t, s, "body").ID
	add := func() document.Comment {
		m, err := s.AddComment(t.Context(), participant.OwnerID, id, document.CommentDraft{Body: "x"})
		require.NoError(t, err)
		return m
	}
	resolve := func(comment string, to bool) error {
		_, err := s.ChangeComment(t.Context(), participant.OwnerID, id, comment, document.CommentChange{Resolved: &to})
		return err
	}
	done := add()
	require.NoError(t, resolve(done.ID, true))
	last := add()
	for range cowork.MaxThreads - 1 {
		add()
	}

	assert.ErrorIs(t, resolve(done.ID, false), document.ErrThreads)
	assert.NoError(t, resolve(last.ID, false), "one already open stays so")
	require.NoError(t, resolve(last.ID, true))
	assert.NoError(t, resolve(done.ID, false))
}
