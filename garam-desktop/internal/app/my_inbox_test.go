package app_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	inboxsqlite "github.com/garamsh/garam/garam-desktop/internal/inbox/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// orgInbox answers garam's rows with what it holds, or with err, and
// notes what was marked.
type orgInbox struct {
	list   inbox.List
	err    error
	marked []inbox.Marks
}

func (o *orgInbox) OrgInboxRows(context.Context, bool) (inbox.List, error) { return o.list, o.err }

func (o *orgInbox) OrgMarkInbox(_ context.Context, m inbox.Marks) error {
	o.marked = append(o.marked, m)
	return nil
}

// askedRow is the Inbox over one personal task a bot gave the owner
// with a question, and the row of it.
func askedRow(t *testing.T, orgs *orgInbox) (*app.MyInboxService, worktask.Personal, inbox.Row) {
	t.Helper()
	own := ownRecords(t)
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	_, err = own.Store.Give(t.Context(), giftOfBot(participant.OwnerID, &task.Question{
		Text: "which?", Buttons: []task.Button{{Label: "a", Kind: task.ButtonDefault}},
	}))
	require.NoError(t, err)
	s := app.NewMyInboxService(inbox.Tasks{Store: own.Store, People: ownerAndBots{}}, inboxsqlite.New(db), orgs,
		movedTo{is: true}, time.Now)
	list, err := s.List(t.Context(), false)
	require.NoError(t, err)
	i := slices.IndexFunc(list.Rows, func(r inbox.Row) bool { return inbox.Own(r.ID) })
	require.GreaterOrEqual(t, i, 0)
	return s, own, list.Rows[i]
}

func yes() *bool { b := true; return &b }

func TestMyInboxService_AnOpenQuestionIsNotPutAway(t *testing.T) {
	s, own, row := askedRow(t, &orgInbox{})

	err := s.Mark(t.Context(), inbox.Marks{IDs: []string{row.ID}, Read: yes(), Done: yes()})

	require.Error(t, err)
	code, _, _ := errorx.CodeOf(err)
	assert.Equal(t, "inbox.your_turn", code)
	list, err := s.List(t.Context(), false)
	require.NoError(t, err)
	require.Len(t, list.Rows, 1)
	assert.False(t, list.Rows[0].Read)
	assert.Equal(t, 1, list.Yours)
	assert.Equal(t, 1, list.Unread)

	_, err = own.Answer(t.Context(), "t1", row.Ask.Question, worktask.AnswerDraft{Words: "a"})
	require.NoError(t, err)
	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{row.ID}, Done: yes()}))
	open, err := s.List(t.Context(), false)
	require.NoError(t, err)
	assert.Empty(t, open.Rows)
	assert.Zero(t, open.Yours)
	away, err := s.List(t.Context(), true)
	require.NoError(t, err)
	require.Len(t, away.Rows, 1)
	require.NotNil(t, away.Rows[0].Outcome)
	assert.Equal(t, "a", away.Rows[0].Outcome.Words)
}

func TestMyInboxService_JoinsBothAndMarksEachRowWhereItIsKept(t *testing.T) {
	orgs := &orgInbox{list: inbox.List{
		Rows:  []inbox.Row{{ID: "r1", Org: "acme", At: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}},
		Yours: 2, Unread: 3,
	}}
	s, _, row := askedRow(t, orgs)

	list, err := s.List(t.Context(), false)
	require.NoError(t, err)
	later := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	require.NoError(t, s.Mark(t.Context(), inbox.Marks{IDs: []string{"r1", row.ID}, Read: yes(), Later: &later}))
	after, err := s.List(t.Context(), false)
	require.NoError(t, err)

	assert.Equal(t, 3, list.Yours)
	assert.Equal(t, 4, list.Unread)
	require.Len(t, orgs.marked, 1)
	assert.Equal(t, []string{"r1"}, orgs.marked[0].IDs)
	assert.Equal(t, 2, after.Yours)
	assert.Equal(t, 3, after.Unread)
}

func TestMyInboxService_AnswersThisPCsRowsWhereGaramIsNotRead(t *testing.T) {
	orgs := &orgInbox{err: errorx.New(errorx.KindUnavailable, "down")}

	s, _, _ := askedRow(t, orgs)
	list, err := s.List(t.Context(), false)

	require.NoError(t, err)
	assert.True(t, list.OrgsUnread)
	assert.Len(t, list.Rows, 1)
}

func giftOfBot(to string, ask *task.Question) personaltask.Gift {
	return personaltask.Gift{ID: "t1", By: "bot", To: to, Title: "pick", Ask: ask}
}
