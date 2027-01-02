package task_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/task"
)

const (
	boss = "user/boss"
	rey  = "bot/rey"
	ian  = "bot/ian"
)

// helped is a task jin does and rey helps with, which hana asked for and
// boss is accountable for.
func helped(status task.Status, next string) task.Task {
	t := given(status, next)
	t.Accountable, t.Helpers = boss, []string{rey}
	return t
}

func TestTaskRehelp_IsWhoeverMayGiveTheTaskOn(t *testing.T) {
	for _, who := range []string{jin, hana, boss} {
		after, err := helped(task.StatusDoing, "").Rehelp(who, []string{rey, ian})
		require.NoError(t, err, who)
		assert.Equal(t, []string{rey, ian}, after.Helpers, who)
		assert.Equal(t, task.StatusDoing, after.Status, who)
	}
	for _, who := range []string{rey, mina, ""} {
		_, err := helped(task.StatusDoing, "").Rehelp(who, []string{rey, ian})
		assert.ErrorIs(t, err, task.ErrParty, "%q adds", who)
	}
	_, err := helped(task.StatusDoing, "").Rehelp(mina, []string{rey})
	assert.ErrorIs(t, err, task.ErrParty, "a stranger sends the list as it is")
}

func TestTaskRehelp_LetsAHelperTakeThemselvesOffAndNothingElse(t *testing.T) {
	two := helped(task.StatusDoing, "")
	two.Helpers = []string{rey, ian}
	after, err := two.Rehelp(rey, []string{ian})
	require.NoError(t, err)
	assert.Equal(t, []string{ian}, after.Helpers)
	assert.Equal(t, []string{rey, ian}, two.Helpers, "the task before is untouched")

	for name, list := range map[string][]string{
		"takes another off": {rey},
		"empties the list":  {},
		"swaps another in":  {mina},
		"stays":             {rey, ian},
		"repeats one":       {ian, ian},
	} {
		_, err := two.Rehelp(rey, list)
		assert.ErrorIs(t, err, task.ErrParty, name)
	}
}

func TestTaskRehelp_KeepsTheAssigneeAndTheLimitOut(t *testing.T) {
	for name, list := range map[string][]string{
		"the assignee": {jin},
		"one twice":    {rey, rey},
		"an empty one": {""},
		"six":          {"a", "b", "c", "d", "e", "f"},
	} {
		_, err := helped(task.StatusDoing, "").Rehelp(hana, list)
		assert.ErrorIs(t, err, task.ErrHelpers, name)
	}
	_, err := helped(task.StatusDoing, "").Rehelp(hana, []string{"a", "b", "c", "d", "e"})
	require.NoError(t, err)
}

func TestTask_AHelperIsInTheTaskAndDoesNotWriteIt(t *testing.T) {
	held := helped(task.StatusDoing, "")
	assert.Contains(t, held.Parties(), rey)
	assert.False(t, held.Writes(rey))
	assert.False(t, held.Deletes(rey))
	assert.False(t, held.SetsAccountable(rey))
	assert.False(t, held.DeletesComment(rey, jin))
}

func TestTaskMovesOf_AHelperReportsAndAsksAlone(t *testing.T) {
	for _, status := range []task.Status{task.StatusPlanned, task.StatusDoing, task.StatusWaiting, task.StatusReview} {
		assert.Equal(t, []task.Move{task.MoveProgress, task.MoveAsk}, helped(status, hana).MovesOf(rey), status)
	}
	assert.Empty(t, helped(task.StatusDone, "").MovesOf(rey))
}

func TestTaskApply_AHelpersMoveLeavesTheTaskAsItIs(t *testing.T) {
	held := helped(task.StatusReview, hana)
	for _, m := range []task.Move{task.MoveProgress, task.MoveAsk} {
		after, err := held.Apply(m, rey, "")
		require.NoError(t, err, m)
		assert.Equal(t, held, after, m)
	}
	_, err := held.Apply(task.MoveAsk, rey, jin)
	require.NoError(t, err, "naming the assignee")
	_, err = held.Apply(task.MoveAsk, rey, hana)
	assert.ErrorIs(t, err, task.ErrTo, "a helper asks the assignee alone")
	_, err = held.Apply(task.MoveProgress, rey, jin)
	assert.ErrorIs(t, err, task.ErrTo)
	for _, m := range []task.Move{task.MoveTake, task.MoveWait, task.MoveReturn, task.MoveFinish, task.MoveReopen, task.MoveAssign} {
		_, err := held.Apply(m, rey, mina)
		assert.ErrorIs(t, err, task.ErrParty, m)
	}
	_, err = helped(task.StatusDone, "").Apply(task.MoveAsk, rey, "")
	assert.ErrorIs(t, err, task.ErrMove)
}

func TestTaskApply_AnAssignTakesTheNewAssigneeFromTheHelpers(t *testing.T) {
	held := helped(task.StatusDoing, "")
	held.Helpers = []string{rey, ian}
	after, err := held.Apply(task.MoveAssign, hana, rey)
	require.NoError(t, err)
	assert.Equal(t, rey, after.Assignee)
	assert.Equal(t, []string{ian}, after.Helpers)
	assert.Equal(t, []string{rey, ian}, held.Helpers, "the task before is untouched")
}

func TestTaskAnswers_AHelpersQuestionIsTheAssigneesAndMovesNothing(t *testing.T) {
	for _, status := range []task.Status{task.StatusPlanned, task.StatusDoing, task.StatusWaiting, task.StatusReview} {
		held := helped(status, mina)
		assert.True(t, held.Answers(jin, rey), status)
		for _, who := range []string{hana, boss, mina, rey} {
			assert.False(t, held.Answers(who, rey), "%s: %s", status, who)
		}
		after, err := held.Answered(jin, rey)
		require.NoError(t, err, status)
		assert.Equal(t, held, after, status)
	}
	assert.False(t, helped(task.StatusDone, "").Answers(jin, rey))
}

func TestTaskWithdraws_AHelperTakenOffTakesTheirQuestionWithThem(t *testing.T) {
	held := helped(task.StatusDoing, "")
	held.Helpers = []string{rey, ian}
	after, err := held.Rehelp(hana, []string{ian})
	require.NoError(t, err)
	assert.True(t, held.Withdraws(after, rey))
	assert.False(t, held.Withdraws(after, ian))
	assert.False(t, held.Withdraws(after, hana))
}

func TestTaskEndsRun_StopsWhoIsNoLongerOnIt(t *testing.T) {
	held := helped(task.StatusDoing, "")
	held.Helpers = []string{rey, ian}
	off, err := held.Rehelp(hana, []string{ian})
	require.NoError(t, err)
	assert.True(t, held.EndsRun(off, rey))
	assert.False(t, held.EndsRun(off, ian))
	assert.False(t, held.EndsRun(off, jin))

	done, err := held.Apply(task.MoveFinish, jin, "")
	require.NoError(t, err)
	passed, err := held.Apply(task.MoveAssign, hana, mina)
	require.NoError(t, err)
	for _, who := range []string{jin, rey, ian} {
		assert.True(t, held.EndsRun(done, who), "done: %s", who)
		assert.True(t, held.EndsRun(passed, who), "passed on: %s", who)
		assert.False(t, held.EndsRun(held, who), "unchanged: %s", who)
	}
}

func TestTaskRehelp_NeedsAnAssignee(t *testing.T) {
	_, err := task.Task{RequestedBy: hana}.Rehelp(hana, []string{rey})
	assert.ErrorIs(t, err, task.ErrNoAssignee)
}
