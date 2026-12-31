package app_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/inbox"
	inboxsqlite "github.com/garamsh/garam/garam-desktop/internal/inbox/sqlite"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/store"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/task"
)

// ownInbox is this PC's Inbox over records whose clock the test sets.
type ownInbox struct {
	s     *app.MyInboxService
	own   worktask.Personal
	marks inbox.Repository
	at    time.Time
}

func newOwnInbox(t *testing.T, orgs *orgInbox, move app.PersonalMove) *ownInbox {
	t.Helper()
	f := &ownInbox{at: time.Now().Add(-time.Hour)}
	records, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{},
		func() time.Time { f.at = f.at.Add(time.Second); return f.at })
	require.NoError(t, err)
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	f.own = worktask.Personal{Store: records.TaskRecords(), People: ownerAndBots{}}
	f.marks = inboxsqlite.New(db)
	f.s = app.NewMyInboxService(inbox.Tasks{Store: f.own.Store, People: ownerAndBots{}}, f.marks, orgs,
		move, time.Now)
	return f
}

func (f *ownInbox) give(t *testing.T, id, by, to string, ask *task.Question) personaltask.Task {
	t.Helper()
	got, err := f.own.Store.Give(t.Context(), personaltask.Gift{ID: id, By: by, To: to, Title: id, Ask: ask})
	require.NoError(t, err)
	return got
}

func (f *ownInbox) step(t *testing.T, id, who string, step personaltask.Step) personaltask.Task {
	t.Helper()
	kept, err := f.own.Store.Get(t.Context(), id)
	require.NoError(t, err)
	step.Over = kept.LastMove().ID
	got, err := f.own.Store.Move(t.Context(), id, who, step)
	require.NoError(t, err)
	return got
}

func (f *ownInbox) list(t *testing.T) inbox.List {
	t.Helper()
	got, err := f.s.List(t.Context(), false)
	require.NoError(t, err)
	return got
}

func moves(rows []inbox.Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Of.Move)
	}
	return out
}

const myself = participant.OwnerID

func TestMyInboxService_HasNoRowOfATaskTheOwnerIsNotIn(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "theirs", "lead", "bot", nil)

	assert.Empty(t, f.list(t).Rows)
}

func TestMyInboxService_HasNoRowOfTheOwnersOwnWords(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "t1", myself, "bot", nil)
	_, err := f.own.Store.Comment(t.Context(), "t1", myself, "c1", "note to self")
	require.NoError(t, err)

	assert.Empty(t, f.list(t).Rows)
}

// Taking a task, progress and waiting are the task's to show.
func TestMyInboxService_HasNoRowOfABotGettingOn(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "t1", myself, "bot", nil)
	f.step(t, "t1", "bot", personaltask.Step{Move: task.MoveTake})
	f.step(t, "t1", "bot", personaltask.Step{Move: task.MoveProgress, Note: "half"})
	f.step(t, "t1", "bot", personaltask.Step{Move: task.MoveWait, Note: "for the build"})

	assert.Empty(t, f.list(t).Rows)
}

// What came to the owner stays after they answered it and after they
// handed the task to another, when they are in it no longer.
func TestMyInboxService_KeepsTheRowsOfATaskTheOwnerLeft(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "t1", "lead", myself, nil)
	f.step(t, "t1", myself, personaltask.Step{Move: task.MoveAssign, To: "bot"})

	assert.Equal(t, []string{"assign"}, moves(f.list(t).Rows))
}

// Only the last move that handed the task over says it is the owner's
// turn, and a question taken back after it does not take that away.
func TestMyInboxService_CountsTheTurnAfterAQuestionIsTakenBack(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	given := f.give(t, "t1", "bot", myself, &task.Question{Text: "which?"})
	_, err := f.own.Store.Withdraw(t.Context(), "t1", "bot", given.Questions[0].ID)
	require.NoError(t, err)

	got := f.list(t)

	assert.Equal(t, 1, got.Yours)
	require.Len(t, got.Rows, 1)
	assert.Equal(t, inbox.TurnYours, got.Rows[0].Turn)
}

func TestMyInboxService_SaysYoursOfTheLastHandingAlone(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "t1", "bot", myself, nil)
	f.step(t, "t1", "bot", personaltask.Step{Move: task.MoveAssign, To: myself})

	got := f.list(t)

	require.Len(t, got.Rows, 2)
	assert.Equal(t, inbox.TurnYours, got.Rows[0].Turn, "the later one")
	assert.Equal(t, inbox.TurnNone, got.Rows[1].Turn)
}

// What waits for the owner is new, what happened before the move off the
// pages is read, and what they put off stays put off.
func TestMyInboxService_SettlesTheRowsOfTasksJustMoved(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "old", "bot", myself, nil)
	f.step(t, "old", "bot", personaltask.Step{Move: task.MoveFinish})
	f.give(t, "waits", "bot", myself, nil)
	f.give(t, "later", "bot", myself, nil)
	until := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	_, err := f.own.Store.Change(t.Context(), "later", 0, func(kept *personaltask.Task) error {
		kept.Later = map[string]time.Time{myself: until}
		return nil
	})
	require.NoError(t, err)

	require.NoError(t, f.s.Settle(t.Context(), []string{"old", "waits", "later"}))
	got := f.list(t)

	assert.Equal(t, 2, got.Unread, "the two that wait")
	assert.Equal(t, 1, got.Yours, "the one not put off")
	for _, r := range got.Rows {
		if r.Link == "task:later" {
			require.NotNil(t, r.Later)
			assert.True(t, r.Later.Equal(until))
		}
	}
	// A mark the owner set since is left as it is.
	require.NoError(t, f.s.Mark(t.Context(), inbox.Marks{IDs: []string{got.Rows[0].ID}, Read: yes()}))
	require.NoError(t, f.s.Settle(t.Context(), []string{"old", "waits", "later"}))
	assert.Equal(t, 1, f.list(t).Unread)
}

func TestMyInboxService_ForgetsTheMarksOfADeletedTask(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "gone", "bot", myself, nil)
	f.give(t, "kept", "bot", myself, nil)
	rows := f.list(t).Rows
	require.Len(t, rows, 2)
	require.NoError(t, f.s.Mark(t.Context(), inbox.Marks{IDs: []string{rows[0].ID, rows[1].ID}, Read: yes()}))
	require.NoError(t, f.own.Store.Delete(t.Context(), "gone"))

	require.NoError(t, f.s.Settle(t.Context(), nil))

	marks, err := f.marks.Marks(t.Context())
	require.NoError(t, err)
	require.Len(t, marks, 1)
	for id := range marks {
		assert.Contains(t, id, "pc:task:kept:")
	}
}

// Reading a row and putting it away arrive as two calls, which may cross.
func TestMyInboxMarks_SetOnlyWhatTheyAreGiven(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	ids, until := []string{"a", "b"}, time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	require.NoError(t, f.marks.Set(t.Context(), ids, inbox.Change{Later: &until}))
	require.NoError(t, f.marks.Set(t.Context(), ids, inbox.Change{Read: yes()}))
	require.NoError(t, f.marks.Set(t.Context(), ids, inbox.Change{Done: yes()}))

	got, err := f.marks.Marks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, inbox.Mark{Read: true, Done: true, Later: until}, got["b"])

	var none time.Time
	require.NoError(t, f.marks.Set(t.Context(), ids, inbox.Change{Later: &none}))
	got, err = f.marks.Marks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, inbox.Mark{Read: true, Done: true}, got["a"])
}

// A row that waits for nothing is kept a year, and one that waits for
// the owner for as long as it does.
func TestMyInboxService_DropsARowAYearOldThatWaitsForNothing(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.at = time.Now().AddDate(-2, 0, 0)
	f.give(t, "old", "bot", myself, nil)
	f.step(t, "old", "bot", personaltask.Step{Move: task.MoveFinish})
	f.give(t, "waits", "bot", myself, nil)

	got := f.list(t)

	require.Len(t, got.Rows, 1)
	assert.Equal(t, "task:waits", got.Rows[0].Link)
}

func TestMyInboxService_KeepsTheRowsOfALinkTogether(t *testing.T) {
	at := func(n int) time.Time { return time.Date(2027, 1, 1, n, 0, 0, 0, time.UTC) }
	f := newOwnInbox(t, &orgInbox{list: inbox.List{Rows: []inbox.Row{
		{ID: "a2", Link: "a", At: at(4)}, {ID: "a1", Link: "a", At: at(1)}, {ID: "b1", Link: "b", At: at(2)},
	}}}, movedTo{is: true})

	got := f.list(t)

	ids := []string{}
	for _, r := range got.Rows {
		ids = append(ids, r.ID)
	}
	assert.Equal(t, []string{"a2", "a1", "b1"}, ids)
}

func TestMyInboxService_RefusesATimeMoreThanAYearOff(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{is: true})
	f.give(t, "t1", "bot", myself, nil)
	id, far := f.list(t).Rows[0].ID, "2600-01-01T00:00:00Z"

	err := f.s.Mark(t.Context(), inbox.Marks{IDs: []string{id}, Later: &far})

	require.ErrorContains(t, err, "a year at most")
	assert.Nil(t, f.list(t).Rows[0].Later)
}

func TestMyInboxService_HasNoPersonalRowBeforeTheMove(t *testing.T) {
	f := newOwnInbox(t, &orgInbox{}, movedTo{})
	f.give(t, "t1", "bot", myself, nil)

	got := f.list(t)

	assert.True(t, got.Moving)
	assert.Empty(t, got.Rows)
	err := f.s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:task:t1:m"}, Read: yes()})
	require.ErrorIs(t, err, worktask.ErrNotMoved)
}

// A keychain that is shut leaves the organizations' rows, says why, and
// does not call a row of this PC unknown.
func TestMyInboxService_AnswersTheOrganizationsRowsWhileTheKeychainIsShut(t *testing.T) {
	records, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"),
		&pagetest.Keyring{Shut: true}, time.Now)
	require.NoError(t, err)
	s := app.NewMyInboxService(inbox.Tasks{Store: records.TaskRecords(), People: ownerAndBots{}}, noMarks{},
		&orgInbox{list: inbox.List{Rows: []inbox.Row{{ID: "r1"}}}}, movedTo{is: true}, time.Now)

	got, err := s.List(t.Context(), false)

	require.NoError(t, err)
	assert.True(t, got.Locked)
	assert.False(t, got.PCUnread)
	assert.Len(t, got.Rows, 1)
	err = s.Mark(t.Context(), inbox.Marks{IDs: []string{"pc:task:t1:m"}, Read: yes()})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "no such row")
}

// noMarks is a database that does not read.
type noMarks struct{ inbox.Repository }

func (noMarks) Marks(context.Context) (map[string]inbox.Mark, error) {
	return nil, errors.New("disk error")
}

func TestMyInboxService_AnswersTheOrganizationsRowsWhereThisPCsDoNotRead(t *testing.T) {
	s := app.NewMyInboxService(inbox.Tasks{Store: ownRecords(t).Store, People: ownerAndBots{}}, noMarks{},
		&orgInbox{list: inbox.List{Rows: []inbox.Row{{ID: "r1"}}}}, movedTo{is: true}, time.Now)

	got, err := s.List(t.Context(), false)

	require.NoError(t, err)
	assert.True(t, got.PCUnread)
	assert.Len(t, got.Rows, 1)
}
