package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	inboxsqlite "github.com/garamsh/garam/garam-desktop/internal/inbox/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/store"
)

type pageNotices struct {
	all  []document.TaskNotice
	read []string
}

func (p *pageNotices) Notices(context.Context, string) ([]document.TaskNotice, error) {
	return p.all, nil
}

func (p *pageNotices) ReadNotices(_ context.Context, _ string, ids []string, _ string) error {
	p.read = append(p.read, ids...)
	return nil
}

func TestMyInboxService_ACommentOnAPageOfThisPCIsARowAndReadingItReadsTheNotice(t *testing.T) {
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	notice := func(id, comment string, at time.Time) document.TaskNotice {
		return document.TaskNotice{
			ID: id, Page: "p1", Comment: comment, Thread: "t1", Title: "Plan",
			Kind: document.NoticeMentioned, By: document.TaskPerson{ID: "bot", Name: "Rex"}, At: at,
		}
	}
	pages := &pageNotices{all: []document.TaskNotice{
		notice("n1", "c1", now.Add(-time.Hour)),
		notice("task", "", now.Add(-time.Hour)),
		notice("aged", "c2", now.AddDate(-2, 0, 0)),
	}}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	s := app.NewMyInboxService(inbox.Tasks{Store: ownRecords(t).Store, People: ownerAndBots{}},
		inboxsqlite.New(db), &orgInbox{}, movedTo{is: true}, func() time.Time { return now },
		app.WithPageNotices(pages))

	list := inboxList(t, s, false)
	require.Equal(t, []string{"pc:notice:n1"}, rowIDs(list.Rows))
	row := list.Rows[0]
	assert.Equal(t, "page/p1#comment=t1", row.Link)
	assert.Equal(t, "Plan", row.Title)
	assert.True(t, row.Of.Mentioned)
	assert.Equal(t, "page", row.Reply)
	assert.Equal(t, 1, list.Unread)

	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{row.ID}, Read: yes()}))

	assert.Equal(t, []string{"n1"}, pages.read)
	assert.Equal(t, 0, inboxList(t, s, false).Unread)
}
