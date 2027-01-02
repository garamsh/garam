package personaltask_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
	"github.com/garamsh/garam/lib/task"
)

func TestGive_MakesATaskThatTellsWhoItIsFor(t *testing.T) {
	s := newFolder(t).Store

	given, err := s.Give(t.Context(), personaltask.Gift{
		ID: "a", By: "owner", To: "bot", Title: "Report", Ask: &task.Question{Text: "Which month?"},
	})

	require.NoError(t, err)
	assert.Equal(t, task.StatusPlanned, given.Status)
	assert.Equal(t, "owner", given.RequestedBy)
	assert.Equal(t, personaltask.NoticeAssigned, given.Notices["bot"].Kind)
	assert.NotContains(t, given.Notices, "owner")
	require.Len(t, given.Moves, 1)
	require.Len(t, given.Questions, 1)
	assert.Equal(t, given.Questions[0].ID, given.LastMove().Question)
	assert.True(t, given.Asks("bot"))
}

func TestGive_GivesOnceWhatIsSentAgain(t *testing.T) {
	s := newFolder(t).Store
	gift := personaltask.Gift{ID: "a", By: "owner", To: "bot", Title: "Report"}
	first, err := s.Give(t.Context(), gift)
	require.NoError(t, err)

	again, err := s.Give(t.Context(), gift)

	require.NoError(t, err)
	assert.Equal(t, first, again)
}

func TestMove_RefusesAMoveOverAnotherThanTheLast(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)

	_, err := s.Move(t.Context(), "a", "bot", personaltask.Step{Move: task.MoveTake, Over: "elsewhere"})
	assert.ErrorIs(t, err, personaltask.ErrMoved)

	taken, err := s.Move(t.Context(), "a", "bot", personaltask.Step{Move: task.MoveTake, Over: given.LastMove().ID})
	require.NoError(t, err)
	assert.Equal(t, task.StatusDoing, taken.Status)
}

func TestMove_MakesAKeyedStepOnce(t *testing.T) {
	s := newFolder(t).Store
	step := personaltask.Step{Move: task.MoveTake, Over: give(t, s).LastMove().ID, Key: "once"}
	first, err := s.Move(t.Context(), "a", "bot", step)
	require.NoError(t, err)

	again, err := s.Move(t.Context(), "a", "bot", step)

	require.NoError(t, err)
	assert.Equal(t, first, again)
}

func TestMove_RefusesWhatTheRulesDo(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)

	_, err := s.Move(t.Context(), "a", "other", personaltask.Step{Move: task.MoveTake, Over: given.LastMove().ID})

	assert.ErrorIs(t, err, task.ErrParty)
}

func TestAnswer_ReturnsTheTaskToWhoeverAskedAndKeepsOneAnswer(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)
	asked, err := s.Move(t.Context(), "a", "bot", personaltask.Step{
		Move: task.MoveAsk, Over: given.LastMove().ID, Ask: &task.Question{Text: "Which month?"},
	})
	require.NoError(t, err)
	question := asked.Questions[0].ID

	answered, err := s.Answer(t.Context(), "a", "owner", question, personaltask.Response{Words: "May"})

	require.NoError(t, err)
	assert.Equal(t, task.StatusPlanned, answered.Status)
	assert.Equal(t, "May", answered.Questions[0].Answer.Words)
	_, err = s.Answer(t.Context(), "a", "owner", question, personaltask.Response{Words: "June"})
	assert.ErrorIs(t, err, personaltask.ErrAnswered)
}

func TestWithdraw_IsTheAskersAlone(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)
	asked, err := s.Move(t.Context(), "a", "bot", personaltask.Step{
		Move: task.MoveAsk, Over: given.LastMove().ID, Ask: &task.Question{Text: "Which month?"},
	})
	require.NoError(t, err)
	question := asked.Questions[0].ID

	_, err = s.Withdraw(t.Context(), "a", "owner", question)
	assert.ErrorIs(t, err, task.ErrParty)

	withdrawn, err := s.Withdraw(t.Context(), "a", "bot", question)
	require.NoError(t, err)
	assert.Equal(t, task.StatusDoing, withdrawn.Status)
	_, err = s.Answer(t.Context(), "a", "owner", question, personaltask.Response{Words: "May"})
	assert.ErrorIs(t, err, personaltask.ErrWithdrawn)
}

func TestPutOff_EndsWhenAnotherMovesTheTask(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)
	_, err := s.PutOff(t.Context(), "a", "owner", at.Add(time.Hour))
	require.NoError(t, err)

	moved, err := s.Move(t.Context(), "a", "bot", personaltask.Step{Move: task.MoveTake, Over: given.LastMove().ID})

	require.NoError(t, err)
	assert.NotContains(t, moved.Later, "owner")
}

func TestReadNotice_LeavesANewerNoticeUnread(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)
	old := given.Notices["bot"].ID

	read, err := s.ReadNotice(t.Context(), "a", "bot", "another")
	require.NoError(t, err)
	assert.Nil(t, read.Notices["bot"].ReadAt)

	read, err = s.ReadNotice(t.Context(), "a", "bot", old)
	require.NoError(t, err)
	assert.NotNil(t, read.Notices["bot"].ReadAt)
}

func give(t *testing.T, s *personaltask.Store) personaltask.Task {
	t.Helper()
	given, err := s.Give(t.Context(), personaltask.Gift{ID: "a", By: "owner", To: "bot", Title: "Report"})
	require.NoError(t, err)
	return given
}

func ask(t *testing.T, s *personaltask.Store, words string) personaltask.Task {
	t.Helper()
	held, err := s.Get(t.Context(), "a")
	require.NoError(t, err)
	asked, err := s.Move(t.Context(), "a", "bot", personaltask.Step{
		Move: task.MoveAsk, Over: held.LastMove().ID, Ask: &task.Question{Text: words},
	})
	require.NoError(t, err)
	return asked
}

func TestMove_WithdrawsTheOpenQuestionWhenTheTaskGoesToAnother(t *testing.T) {
	s := newFolder(t).Store
	give(t, s)
	asked := ask(t, s, "Which month?")

	got, err := s.Move(t.Context(), "a", "owner", personaltask.Step{Move: task.MoveAssign, To: "other", Over: asked.LastMove().ID})

	require.NoError(t, err)
	assert.NotNil(t, got.Questions[0].WithdrawnAt)
}

func TestMove_KeepsTheLatestMovesAlone(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)
	got, err := s.Change(t.Context(), "a", 0, func(held *personaltask.Task) error {
		for len(held.Moves) < 200 {
			held.Moves = append(held.Moves, held.Moves[0])
		}
		return nil
	})
	require.NoError(t, err)

	got, err = s.Move(t.Context(), "a", "bot", personaltask.Step{Move: task.MoveTake, Over: given.LastMove().ID})

	require.NoError(t, err)
	assert.Len(t, got.Moves, 200)
	assert.Equal(t, string(task.MoveTake), got.LastMove().Move)
}

func TestAnswer_PassesTheTurnOnlyOnceNoQuestionIsLeft(t *testing.T) {
	s := newFolder(t).Store
	give(t, s)
	ask(t, s, "Which month?")
	asked, err := s.Change(t.Context(), "a", 0, func(held *personaltask.Task) error {
		second := held.Questions[0]
		second.ID = "second"
		held.Questions = append(held.Questions, second)
		return nil
	})
	require.NoError(t, err)

	got, err := s.Answer(t.Context(), "a", "owner", asked.Questions[0].ID, personaltask.Response{Words: "May"})

	require.NoError(t, err)
	assert.Equal(t, "owner", got.Next)
}

func TestAnswer_RefusesAnAnswerOverAnotherMoveThanTheLast(t *testing.T) {
	s := newFolder(t).Store
	give(t, s)
	asked := ask(t, s, "Which month?")
	seen := "elsewhere"

	_, err := s.Answer(t.Context(), "a", "owner", asked.Questions[0].ID, personaltask.Response{Words: "May", Over: &seen})

	assert.ErrorIs(t, err, personaltask.ErrMoved)
}

func TestMove_KeepsWhenATaskWasDone(t *testing.T) {
	s := newFolder(t).Store
	given := give(t, s)

	done, err := s.Move(t.Context(), "a", "owner", personaltask.Step{Move: task.MoveFinish, Over: given.LastMove().ID})

	require.NoError(t, err)
	require.NotNil(t, done.DoneAt)
	assert.Equal(t, at, *done.DoneAt)
}

func TestGive_RefusesATaskWithNoTitle(t *testing.T) {
	s := newFolder(t).Store

	_, err := s.Give(t.Context(), personaltask.Gift{ID: "a", By: "owner", To: "bot"})

	assert.ErrorIs(t, err, task.ErrTitle)
}

func TestAnswer_TakesSeveralOfAQuestionThatTakesSeveral(t *testing.T) {
	f := newFolder(t)
	given := give(t, f.Store)
	asked, err := f.Store.Move(t.Context(), "a", "bot", personaltask.Step{
		Move: task.MoveAsk, Over: given.LastMove().ID, Ask: &task.Question{
			Text: "Which months?", Context: "The report covers two.", Multiple: true,
			Buttons: []task.Button{
				{Label: "May", Kind: task.ButtonDefault}, {Label: "June", Kind: task.ButtonDefault}, {Label: "July", Kind: task.ButtonDefault},
			},
		},
	})
	require.NoError(t, err)
	question := asked.Questions[0].ID
	f.open(t)

	answered, err := f.Store.Answer(t.Context(), "a", "owner", question, personaltask.Response{Picks: []int{2, 0}})

	require.NoError(t, err)
	kept := answered.Questions[0]
	assert.Equal(t, "The report covers two.", kept.Question.Context)
	assert.True(t, kept.Question.Multiple)
	assert.Equal(t, []int{0, 2}, kept.Answer.Picks)
}
