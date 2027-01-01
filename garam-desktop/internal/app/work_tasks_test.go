package app_test

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/app"
	"github.com/garamsh/garam/garam-desktop/internal/document"
	"github.com/garamsh/garam/garam-desktop/internal/document/disk"
	"github.com/garamsh/garam/garam-desktop/internal/document/page/pagetest"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/garam-desktop/internal/worktask"
	"github.com/garamsh/garam/lib/errorx"
	"github.com/garamsh/garam/lib/task"
)

// orgWork answers the organizations' open tasks with what it holds, or
// with err. A call on one task is not expected.
type orgWork struct {
	app.OrgWorkTasks
	list worktask.List
	err  error
}

func (o orgWork) OrgWorkList(context.Context, string, bool) (worktask.List, error) {
	return o.list, o.err
}

func ownRecords(t *testing.T) worktask.Personal {
	t.Helper()
	at := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	now := func() time.Time { at = at.Add(time.Second); return at }
	store, err := disk.Open(t.Context(), filepath.Join(t.TempDir(), "cowork"), &pagetest.Keyring{}, now)
	require.NoError(t, err)
	return worktask.Personal{Store: store.TaskRecords(), People: ownerAndBots{}}
}

func moved(is bool) func() bool { return func() bool { return is } }

// movedTo is a move that left the pages unmoved.
type movedTo struct {
	is      bool
	unmoved []string
}

func (m movedTo) Moved() bool                        { return m.is }
func (m movedTo) Left() (unmoved, unopened []string) { return m.unmoved, nil }

func TestWorkTaskService_WritesNoPersonalTaskWhileThePagesAreWritten(t *testing.T) {
	own := ownRecords(t)
	s := app.NewWorkTaskService(own, orgWork{}, movedTo{is: false})

	_, err := s.Create(t.Context(), "", worktask.Draft{ID: "t1", Title: "pick"})
	require.ErrorIs(t, err, worktask.ErrNotMoved)
	require.ErrorIs(t, s.Comment(t.Context(), "", "t1", "c1", "a"), worktask.ErrNotMoved)

	kept, _, err := own.Store.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept)
	list, err := s.List(t.Context(), false)
	require.NoError(t, err)
	assert.True(t, list.Moving)
}

func TestCoworkTaskService_WritesNoPersonalTaskOnceTheyHaveLeftThePages(t *testing.T) {
	pages := ownTasks(t)
	task, question := askedOfOwner(t, pages)
	orgs := &orgTasks{}
	s := app.NewCoworkTaskService(pages, orgs, app.WithMoved(moved(true)))
	before, err := pages.Task(t.Context(), participant.OwnerID, task.Page)
	require.NoError(t, err)

	writes := map[string]func() error{
		"create": func() error {
			_, err := s.Create(t.Context(), "", document.TaskDraft{Title: "more"})
			return err
		},
		"move": func() error {
			_, err := s.Move(t.Context(), "", task.Page, document.TaskMoveDraft{Move: "start", Over: task.Last.ID})
			return err
		},
		"defer": func() error {
			return s.Defer(t.Context(), "", task.Page, time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC))
		},
		"resume": func() error { return s.Resume(t.Context(), "", task.Page) },
		"answer": func() error {
			_, err := s.Answer(t.Context(), "", task.Page, question, document.TaskAnswerDraft{Words: "a"})
			return err
		},
		"withdraw": func() error {
			_, err := s.Withdraw(t.Context(), "", task.Page, question)
			return err
		},
		"read a notice": func() error { return s.ReadNotice(t.Context(), false, "n") },
	}
	for name, write := range writes {
		var refused *document.Refused
		require.ErrorAs(t, write(), &refused, name)
		assert.Equal(t, http.StatusGone, refused.Status, name)
		code, _, _ := errorx.CodeOf(refused.Err)
		assert.Equal(t, "app.update_needed", code, name)
	}
	after, err := pages.Task(t.Context(), participant.OwnerID, task.Page)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestWorkTaskService_ListsBothSpacesAndActsOnAPersonalTask(t *testing.T) {
	own := ownRecords(t)
	orgs := orgWork{list: worktask.List{Tasks: []worktask.Task{{Space: "acme", ID: "w", Stage: "waiting"}}}}
	s := app.NewWorkTaskService(own, orgs, movedTo{is: true})

	made, err := s.Create(t.Context(), "", worktask.Draft{
		ID: "t1", Title: "pick", Assignee: participant.OwnerID,
	})
	require.NoError(t, err)
	assert.Equal(t, "yours", made.Stage)
	assert.Contains(t, made.Moves, "finish")
	require.NoError(t, s.Comment(t.Context(), "", "t1", "c1", "seen"))
	list, err := s.List(t.Context(), false)
	require.NoError(t, err)
	require.Len(t, list.Tasks, 2)
	assert.Equal(t, []string{"t1", "w"}, []string{list.Tasks[0].ID, list.Tasks[1].ID})
	assert.True(t, list.Tasks[0].Mine, "a task the person gave themselves")

	done, err := s.Move(t.Context(), "", "t1", worktask.MoveDraft{Move: "finish", Over: made.Last.ID})
	require.NoError(t, err)
	assert.Equal(t, "done", done.Status)
	detail, err := s.Task(t.Context(), "", "t1")
	require.NoError(t, err)
	assert.Len(t, detail.Moves, 2)
	require.Len(t, detail.Comments, 1)
	assert.Equal(t, participant.OwnerID, detail.Comments[0].By.ID)

	require.NoError(t, s.Delete(t.Context(), "", "t1"))
	kept, _, err := own.Store.List(t.Context())
	require.NoError(t, err)
	assert.Empty(t, kept)
}

func TestWorkTaskService_KeepsWhereAPersonalTaskWasMadeFrom(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{}, movedTo{is: true})
	draft := worktask.Draft{ID: "t1", Title: "pick", Origin: "chat/m7"}

	made, err := s.Create(t.Context(), "", draft)
	require.NoError(t, err)
	assert.Equal(t, "chat/m7", made.Origin)
	list, err := s.List(t.Context(), false)
	require.NoError(t, err)
	require.Len(t, list.Tasks, 1)
	assert.Equal(t, "chat/m7", list.Tasks[0].Origin)

	_, err = s.Create(t.Context(), "", worktask.Draft{ID: "t2", Title: "not of a chat"})
	require.NoError(t, err)
	from, err := s.FromChat(t.Context())
	require.NoError(t, err)
	require.Len(t, from, 1)
	assert.Equal(t, "t1", from[0].ID)

	draft.Origin = "chat/m8"
	_, err = s.Create(t.Context(), "", draft)
	require.Error(t, err, "the same ID from another message is another task")
}

func TestWorkTaskService_SetsAPersonalTasksDueOverTheVersionRead(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{}, movedTo{is: true})
	made, err := s.Create(t.Context(), "", worktask.Draft{ID: "t1", Title: "pick"})
	require.NoError(t, err)

	dated, err := s.SetDue(t.Context(), "", "t1", "2027-01-08", made.Version)
	require.NoError(t, err)
	assert.Equal(t, "2027-01-08", dated.Due)
	_, err = s.SetDue(t.Context(), "", "t1", "2027-01-09", made.Version)
	require.Error(t, err, "a due date written since the version read")
	_, err = s.SetDue(t.Context(), "", "t1", "soon", dated.Version)
	require.Error(t, err, "what is no day")

	cleared, err := s.SetDue(t.Context(), "", "t1", "", dated.Version)
	require.NoError(t, err)
	assert.Empty(t, cleared.Due)
}

func TestWorkTaskService_AnswersThePersonalPartWhereTheOrganizationsAreNotRead(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{err: errorx.New(errorx.KindUnavailable, "down")}, movedTo{is: true})
	_, err := s.Create(t.Context(), "", worktask.Draft{ID: "t1", Title: "pick"})
	require.NoError(t, err)

	got, err := s.List(t.Context(), false)

	require.NoError(t, err)
	assert.True(t, got.OrgsUnread)
	assert.Len(t, got.Tasks, 1)
}

type givingWork struct {
	orgWork
	refused error
}

func (g givingWork) OrgWorkGive(context.Context, string, string, string, string, string) (worktask.Task, error) {
	return worktask.Task{}, g.refused
}

type touched struct {
	app.Errands
	times int
}

func (t *touched) Touch() { t.times++ }

// A given task's errand waits for this PC, so it is woken at once; a
// refused give left nothing for it to take.
func TestWorkTaskService_WakesTheErrandsForAGivenTaskAlone(t *testing.T) {
	for name, refused := range map[string]error{"given": nil, "refused": errors.New("no")} {
		errands := &touched{}
		s := app.NewWorkTaskService(
			ownRecords(t), givingWork{refused: refused}, movedTo{is: true}, app.WithWorkErrands(errands))

		_, _ = s.Give(t.Context(), "acme", "task", "errand", "bot", "over")

		want := 1
		if refused != nil {
			want = 0
		}
		if errands.times != want {
			t.Errorf("%s: woken %d times, want %d", name, errands.times, want)
		}
	}
}

func TestWorkTaskService_RefusesADueDateOfAPersonalTaskTheOwnerDoesNotWrite(t *testing.T) {
	records := ownRecords(t)
	_, err := records.Store.Create(t.Context(), personaltask.Task{
		ID: "t1", Title: "pick", Status: task.StatusPlanned, Assignee: "bot-a", RequestedBy: "bot-b",
	})
	require.NoError(t, err)
	s := app.NewWorkTaskService(records, orgWork{}, movedTo{is: true})

	_, err = s.SetDue(t.Context(), "", "t1", "2027-01-08", 1)

	require.ErrorIs(t, err, task.ErrParty)
}

func TestWorkTaskService_ChangesAPersonalTasksWordsAndComments(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{}, movedTo{is: true})
	made, err := s.Create(t.Context(), "", worktask.Draft{ID: "t1", Title: "pick", Links: []string{"page/a"}})
	require.NoError(t, err)
	title, text, empty := "choose", "one of two", ""

	changed, err := s.Change(t.Context(), "", "t1", &title, &text, made.Version)
	require.NoError(t, err)
	assert.Equal(t, []string{"choose", "one of two"}, []string{changed.Title, changed.Text})
	_, err = s.Change(t.Context(), "", "t1", &title, nil, made.Version)
	require.Error(t, err, "words written since the version read")
	_, err = s.Change(t.Context(), "", "t1", &empty, nil, changed.Version)
	require.ErrorIs(t, err, task.ErrTitle)

	unlinked, err := s.Unlink(t.Context(), "", "t1", "page/a", changed.Version)
	require.NoError(t, err)
	assert.Empty(t, unlinked.Links)

	require.NoError(t, s.Comment(t.Context(), "", "t1", "c1", "seen"))
	require.NoError(t, s.EditComment(t.Context(), "", "t1", "c1", "read"))
	detail, err := s.Task(t.Context(), "", "t1")
	require.NoError(t, err)
	require.Len(t, detail.Comments, 1)
	assert.Equal(t, "read", detail.Comments[0].Body)
	require.NoError(t, s.DeleteComment(t.Context(), "", "t1", "c1"))
	detail, err = s.Task(t.Context(), "", "t1")
	require.NoError(t, err)
	assert.Empty(t, detail.Comments)
}

func TestWorkTaskService_RefusesTheWordsOfAPersonalTaskTheOwnerDoesNotWrite(t *testing.T) {
	records := ownRecords(t)
	_, err := records.Store.Create(t.Context(), personaltask.Task{
		ID: "t1", Title: "pick", Status: task.StatusPlanned, Assignee: "bot-a", RequestedBy: "bot-b",
	})
	require.NoError(t, err)
	s := app.NewWorkTaskService(records, orgWork{}, movedTo{is: true})
	title := "mine now"

	_, err = s.Change(t.Context(), "", "t1", &title, nil, 1)

	require.ErrorIs(t, err, task.ErrParty)
}

func TestWorkTaskService_AnswersThePersonalTasksOfAPageAndThoseNamed(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{}, movedTo{is: true})
	linked, err := s.Create(t.Context(), "", worktask.Draft{
		ID: "t1", Title: "pick", Assignee: participant.OwnerID, Links: []string{"page/p1#comment=c"},
	})
	require.NoError(t, err)
	_, err = s.Create(t.Context(), "", worktask.Draft{ID: "t2", Title: "other", Links: []string{"page/p12"}})
	require.NoError(t, err)
	_, err = s.Move(t.Context(), "", "t1", worktask.MoveDraft{Move: "finish", Over: linked.Last.ID})
	require.NoError(t, err)

	of, err := s.OfPage(t.Context(), "", "p1")
	require.NoError(t, err)
	require.Len(t, of, 1, "a done task stays on its page, and page/p12 is another")
	assert.Equal(t, "t1", of[0].ID)
	named, err := s.ByIDs(t.Context(), "", []string{"t2", "gone"})
	require.NoError(t, err)
	require.Len(t, named, 1)
	assert.Equal(t, "t2", named[0].ID)
}

func TestWorkTaskService_ReadsNoPersonalTasksOfAPageBeforeTheyMove(t *testing.T) {
	s := app.NewWorkTaskService(ownRecords(t), orgWork{}, movedTo{is: false})

	_, err := s.OfPage(t.Context(), "", "p1")
	require.ErrorIs(t, err, worktask.ErrNotMoved)
}
