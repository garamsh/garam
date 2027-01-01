package app_test

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/document"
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

// TestBotComments_TheInboxHoldsTheRowsOfItsTasks holds that a bot's
// inbox has the rows of the personal tasks once they have moved, and
// that what the bot marks there is its mark alone.
func TestBotComments_TheInboxHoldsTheRowsOfItsTasks(t *testing.T) {
	o := newOffice(t, "Body.")
	own := ownRecords(t)
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	marks := inboxsqlite.New(db)
	_, err = own.Store.Give(t.Context(), personaltask.Gift{ID: "t1", By: participant.OwnerID, To: "mira", Title: "pick"})
	require.NoError(t, err)
	comments := app.NewBotComments(o.home, o.home, document.NewTaskService(o.home, o.folk, nil, time.Now), o.folk)
	moved := false
	comments.WithTaskRows(inbox.Tasks{Store: own.Store, People: ownerAndBots{}}, marks, func() bool { return moved })
	rows := func(bot string, unread bool) []bottool.Notice {
		out, _, err := comments.Notices(t.Context(), bot, unread)
		require.NoError(t, err)
		return out
	}
	assert.Empty(t, rows("mira", false), "the pages tell the tasks until they move")

	moved = true
	all := rows("mira", true)
	require.Len(t, all, 1)
	assert.Equal(t, []string{"task", "assign", "t1", "pick", participant.OwnerID},
		[]string{all[0].Kind, all[0].What, all[0].Task, all[0].Title, all[0].By.ID})
	assert.True(t, all[0].Turn)
	assert.Empty(t, rows("noor", false), "a bot not in the task is told nothing of it")

	require.NoError(t, comments.ReadNotices(t.Context(), "noor", []string{all[0].ID}))
	assert.Len(t, rows("mira", true), 1, "another bot marks nothing of mira's")
	require.NoError(t, comments.ReadNotices(t.Context(), "mira", []string{all[0].ID}))
	assert.Empty(t, rows("mira", true))
	assert.Len(t, rows("mira", false), 1)
	kept, err := marks.Marks(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{inbox.BotMarkID("mira", all[0].ID)}, slices.Collect(maps.Keys(kept)))
}

// TestMyInboxService_SettlesWhatABotSawBeforeTheMove holds that the
// rows of a task made of a page that do not wait for a bot start read,
// and that a bot's marks go with their task.
func TestMyInboxService_SettlesWhatABotSawBeforeTheMove(t *testing.T) {
	own := ownRecords(t)
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	marks := inboxsqlite.New(db)
	_, err = own.Store.Give(t.Context(), personaltask.Gift{ID: "t1", By: participant.OwnerID, To: "mira", Title: "pick"})
	require.NoError(t, err)
	require.NoError(t, own.Comment(t.Context(), "t1", "c1", "Start with the books."))
	s := app.NewMyInboxService(inbox.Tasks{Store: own.Store, People: ownerAndBots{}}, marks, &orgInbox{},
		movedTo{is: true}, time.Now)
	stale := inbox.BotMarkID("mira", "pc:task:gone:m1")
	named := inbox.BotMarkID("grn:acme/iam/bot/mira", "pc:task:gone:m1")
	require.NoError(t, marks.Start(t.Context(), map[string]inbox.Mark{stale: {Read: true}, named: {Read: true}}))

	require.NoError(t, s.Settle(t.Context(), []string{"t1"}))

	kept, err := marks.Marks(t.Context())
	require.NoError(t, err)
	assert.NotContains(t, kept, stale)
	assert.NotContains(t, kept, named, "a bot named with slashes")
	var read []string
	for id, m := range kept {
		if m.Read {
			read = append(read, id)
		}
	}
	require.Len(t, read, 1)
	assert.True(t, strings.HasPrefix(read[0], inbox.BotMarkID("mira", "pc:comment:t1:")), read[0])
}

// TestBotComments_ABotThatLeftATaskHasNoneOfIt holds that a bot moved
// out of a task is told nothing of it: no comment, move or title change
// since, and none of what came before (ADR-0475 decision 5).
func TestBotComments_ABotThatLeftATaskHasNoneOfIt(t *testing.T) {
	o := newOffice(t, "Body.")
	own, comments := movedRows(t, o)
	_, err := own.Store.Give(t.Context(), personaltask.Gift{ID: "t1", By: participant.OwnerID, To: "mira", Title: "pick"})
	require.NoError(t, err)
	require.Len(t, noticesOf(t, comments, "mira"), 1)

	move(t, own, "t1", participant.OwnerID, personaltask.Step{Move: task.MoveAssign, To: "noor", Note: "yours now"})
	require.NoError(t, own.Comment(t.Context(), "t1", "c1", "Start with the books."))
	_, err = own.Store.Change(t.Context(), "t1", 0, func(kept *personaltask.Task) error {
		kept.Title = "pick the other"
		return nil
	})
	require.NoError(t, err)

	assert.Empty(t, noticesOf(t, comments, "mira"))
	assert.NotEmpty(t, noticesOf(t, comments, "noor"))
}

// TestBotComments_TellsNothingTwiceOfAPageThatWasATask holds that what
// the page of a moved task tells is left out, and what another page
// tells stays.
func TestBotComments_TellsNothingTwiceOfAPageThatWasATask(t *testing.T) {
	o := newOffice(t, "Body.")
	own, comments := movedRows(t, o)
	other, err := o.home.CreatePage(t.Context(), participant.OwnerID, "", "")
	require.NoError(t, err)
	o.add(t, document.CommentDraft{Body: mention("mira")})
	_, err = o.home.AddComment(t.Context(), participant.OwnerID, other.ID, document.CommentDraft{Body: mention("mira")})
	require.NoError(t, err)
	require.Len(t, noticesOf(t, comments, "mira"), 2)

	_, err = own.Store.Give(t.Context(), personaltask.Gift{ID: o.page.ID, By: participant.OwnerID, To: "mira", Title: "Plan"})
	require.NoError(t, err)

	var pages []string
	for _, n := range noticesOf(t, comments, "mira") {
		if n.Page != "" {
			pages = append(pages, n.Page)
		}
	}
	assert.Equal(t, []string{other.ID}, pages)
}

// TestBotComments_ALongInboxKeepsWhatWaitsForTheBot holds that the row
// that is the bot's turn is answered though 50 newer ones stand.
func TestBotComments_ALongInboxKeepsWhatWaitsForTheBot(t *testing.T) {
	o := newOffice(t, "Body.")
	own, comments := movedRows(t, o)
	_, err := own.Store.Give(t.Context(), personaltask.Gift{ID: "t1", By: participant.OwnerID, To: "mira", Title: "pick"})
	require.NoError(t, err)
	for i := range 55 {
		require.NoError(t, own.Comment(t.Context(), "t1", fmt.Sprintf("c%d", i), "More."))
	}

	all, more, err := comments.Notices(t.Context(), "mira", false)

	require.NoError(t, err)
	assert.True(t, more)
	require.Len(t, all, 50)
	assert.True(t, all[49].Turn)
	assert.Equal(t, "assign", all[49].What)
}

// TestInboxTasks_SaysWhoWroteTheLineOfEachRow holds that a row says who
// wrote its line, which is not who it is from where the line is the
// question another answered.
func TestInboxTasks_SaysWhoWroteTheLineOfEachRow(t *testing.T) {
	own := ownRecords(t)
	rows := inbox.Tasks{Store: own.Store, People: ownerAndBots{}}
	owner := participant.OwnerID
	_, err := own.Store.Give(t.Context(), personaltask.Gift{ID: "t1", By: owner, To: "mira", Title: "pick", Text: "x"})
	require.NoError(t, err)
	move(t, own, "t1", "mira", personaltask.Step{Move: task.MoveAsk, Ask: &task.Question{Text: "Which one?"}})
	asked, err := own.Store.Get(t.Context(), "t1")
	require.NoError(t, err)
	_, err = own.Store.Answer(t.Context(), "t1", owner, asked.Questions[0].ID, personaltask.Response{Words: "The red."})
	require.NoError(t, err)
	move(t, own, "t1", "mira", personaltask.Step{Move: task.MoveReturn, Note: "Done, see."})
	move(t, own, "t1", owner, personaltask.Step{Move: task.MoveFinish, Note: "Good."})
	move(t, own, "t1", owner, personaltask.Step{Move: task.MoveReopen, Note: "Once more."})
	require.NoError(t, own.Comment(t.Context(), "t1", "c1", "Start with the books."))

	var got []string
	for _, reader := range []string{owner, "mira"} {
		rows.Reader = reader
		all, _, err := rows.Rows(t.Context(), time.Time{})
		require.NoError(t, err)
		for _, r := range all {
			got = append(got, strings.Join([]string{reader, cmp.Or(r.Of.Move, r.Of.Type), r.From.ID, r.LineBy}, " "))
		}
	}

	assert.ElementsMatch(t, []string{
		owner + " ask mira mira",
		owner + " return mira mira",
		"mira assign " + owner + " " + owner,
		"mira answer " + owner + " mira",
		"mira finish " + owner + " " + owner,
		"mira reopen " + owner + " " + owner,
		"mira comment " + owner + " " + owner,
	}, got)
}

// movedRows has o's bots read the rows of the personal tasks, moved.
func movedRows(t *testing.T, o *office) (worktask.Personal, *app.BotComments) {
	t.Helper()
	own := worktask.Personal{Store: o.home.TaskRecords(), People: ownerAndBots{}}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "hub.db"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	comments := app.NewBotComments(o.home, o.home, document.NewTaskService(o.home, o.folk, nil, time.Now), o.folk)
	comments.WithTaskRows(inbox.Tasks{Store: own.Store, People: ownerAndBots{}}, inboxsqlite.New(db), moved(true))
	return own, comments
}

func noticesOf(t *testing.T, comments *app.BotComments, bot string) []bottool.Notice {
	t.Helper()
	out, _, err := comments.Notices(t.Context(), bot, false)
	require.NoError(t, err)
	return out
}

// move makes who's step on the task id over its last move.
func move(t *testing.T, own worktask.Personal, id, who string, step personaltask.Step) {
	t.Helper()
	kept, err := own.Store.Get(t.Context(), id)
	require.NoError(t, err)
	step.Over = kept.LastMove().ID
	_, err = own.Store.Move(t.Context(), id, who, step)
	require.NoError(t, err)
}

// TestInboxTasks_SaysOnceForEachWritingThatAPageSplitFromItsTask holds
// that a page an earlier version wrote after its task was made has a row
// of the owner's, which keeps its mark, and none of a bot's.
func TestInboxTasks_SaysOnceForEachWritingThatAPageSplitFromItsTask(t *testing.T) {
	own := ownRecords(t)
	page := personaltask.Page{
		ID: "p1", Title: "Report", Body: "words", Version: 3,
		Task:      task.Task{Status: task.StatusPlanned, Assignee: "mira", RequestedBy: participant.OwnerID},
		CreatedAt: time.Now().Add(-time.Hour), ChangedAt: time.Now().Add(-time.Minute),
	}
	_, err := own.Store.Copy(t.Context(), []personaltask.Page{page})
	require.NoError(t, err)
	owned := inbox.Tasks{Store: own.Store, People: ownerAndBots{}}
	split := func(tasks inbox.Tasks) (out []inbox.Row) {
		rows, _, err := tasks.Rows(t.Context(), time.Time{})
		require.NoError(t, err)
		for _, row := range rows {
			if row.Of.Event == inbox.EventDiverged {
				out = append(out, row)
			}
		}
		return out
	}
	assert.Empty(t, split(owned))

	_, err = own.Store.Move(t.Context(), "p1", "mira", personaltask.Step{Move: task.MoveTake})
	require.NoError(t, err)
	page.Body = "other words"
	_, err = own.Store.Copy(t.Context(), []personaltask.Page{page})
	require.NoError(t, err)

	rows := split(owned)
	require.Len(t, rows, 1)
	assert.Equal(t, []string{"task:p1", "Report", inbox.TurnNone}, []string{rows[0].Link, rows[0].Title, rows[0].Turn})
	gone, err := owned.Gone(t.Context(), []string{rows[0].ID})
	require.NoError(t, err)
	assert.Empty(t, gone, "a mark on the row stays while its task does")
	assert.Empty(t, split(inbox.Tasks{Store: own.Store, People: ownerAndBots{}, Reader: "mira"}))
}
