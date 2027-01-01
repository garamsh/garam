package task_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/task"
)

const (
	hana = "user/hana"
	jin  = "bot/jin"
	mina = "user/mina"
)

func given(status task.Status, next string) task.Task {
	return task.Task{Status: status, Assignee: jin, RequestedBy: hana, Next: next}
}

func TestTaskStageFor_SaysWhoseTurnItIs(t *testing.T) {
	tests := []struct {
		name   string
		task   task.Task
		viewer string
		want   task.Stage
	}{
		{"given to someone else", given(task.StatusPlanned, ""), hana, task.StageDelivered},
		{"given to the viewer", given(task.StatusPlanned, ""), jin, task.StageYours},
		{"given with no status set", given("", ""), hana, task.StageDelivered},
		{"being done", given(task.StatusDoing, ""), jin, task.StageDoing},
		{"waiting on something outside", given(task.StatusWaiting, ""), hana, task.StageWaiting},
		{"in review on the viewer", given(task.StatusReview, hana), hana, task.StageYours},
		{"in review on someone else", given(task.StatusReview, mina), hana, task.StageWaiting},
		{"in review on nobody", given(task.StatusReview, ""), hana, task.StageWaiting},
		{"in review on nobody, seen by nobody", given(task.StatusReview, ""), "", task.StageWaiting},
		{"done", given(task.StatusDone, ""), jin, task.StageDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.task.StageFor(tt.viewer))
		})
	}
}

func TestTaskCalls_LeavesOutWhatOneGaveOneself(t *testing.T) {
	assert.True(t, given(task.StatusPlanned, "").Calls(jin, false))
	assert.False(t, given(task.StatusPlanned, "").Calls(hana, false))
	own := task.Task{Status: task.StatusPlanned, Assignee: hana, RequestedBy: hana}
	assert.Equal(t, task.StageYours, own.StageFor(hana))
	assert.False(t, own.Calls(hana, false))
	assert.True(t, own.Calls(hana, true), "a bot asks its owner in the owner's own task")
	own.Status, own.Next = task.StatusReview, hana
	assert.True(t, own.Calls(hana, false))
}

func TestTaskApply_AsksWaitsAndFinishes(t *testing.T) {
	got, err := task.New(hana, jin)
	require.NoError(t, err)
	assert.Equal(t, given(task.StatusPlanned, ""), got)

	steps := []struct {
		move task.Move
		who  string
		to   string
		want task.Task
	}{
		{task.MoveTake, jin, "", given(task.StatusDoing, "")},
		{task.MoveProgress, jin, "", given(task.StatusDoing, "")},
		{task.MoveAsk, jin, "", given(task.StatusReview, hana)},
		{task.MoveTake, jin, "", given(task.StatusDoing, "")},
		{task.MoveAsk, jin, mina, given(task.StatusReview, mina)},
		{task.MoveTake, jin, "", given(task.StatusDoing, "")},
		{task.MoveWait, jin, "", given(task.StatusWaiting, "")},
		{task.MoveReturn, jin, "", given(task.StatusReview, hana)},
		{task.MoveFinish, hana, "", given(task.StatusDone, "")},
		{task.MoveReopen, hana, "", given(task.StatusPlanned, "")},
	}
	for _, s := range steps {
		got, err = got.Apply(s.move, s.who, s.to)
		require.NoError(t, err, s.move)
		assert.Equal(t, s.want, got, s.move)
	}
}

func TestTaskApply_RefusesAMoveThatIsNotTheirs(t *testing.T) {
	self := task.Task{Status: task.StatusDoing, Assignee: hana, RequestedBy: hana}
	tests := []struct {
		name string
		task task.Task
		move task.Move
		who  string
		to   string
		want error
	}{
		{"a task with no assignee", task.Task{RequestedBy: hana}, task.MoveFinish, hana, "", task.ErrNoAssignee},
		{"the requester takes it up", given(task.StatusPlanned, ""), task.MoveTake, hana, "", task.ErrParty},
		{"a stranger finishes it", given(task.StatusDoing, ""), task.MoveFinish, mina, "", task.ErrParty},
		{"nobody finishes it", given(task.StatusDoing, ""), task.MoveFinish, "", "", task.ErrParty},
		{"whoever was asked finishes it", given(task.StatusReview, mina), task.MoveFinish, mina, "", task.ErrParty},
		{"a done task taken up", given(task.StatusDone, ""), task.MoveTake, jin, "", task.ErrMove},
		{"an unknown move", given(task.StatusDoing, ""), "steal", jin, "", task.ErrMove},
		{"an ask of oneself", given(task.StatusDoing, ""), task.MoveAsk, jin, jin, task.ErrTo},
		{"a return to oneself", self, task.MoveReturn, hana, "", task.ErrTo},
		{"a take that names someone", given(task.StatusPlanned, ""), task.MoveTake, jin, mina, task.ErrTo},
		{"an assign to nobody", given(task.StatusPlanned, ""), task.MoveAssign, hana, "", task.ErrTo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.task.Apply(tt.move, tt.who, tt.to)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestTaskAssign_KeepsWhoFirstAskedAndATaskThatIsDone(t *testing.T) {
	moved, err := given(task.StatusReview, mina).Apply(task.MoveAssign, hana, "bot/ian")
	require.NoError(t, err)
	assert.Equal(t, task.Task{Status: task.StatusPlanned, Assignee: "bot/ian", RequestedBy: hana}, moved)

	done, err := given(task.StatusDone, "").Apply(task.MoveAssign, jin, "bot/ian")
	require.NoError(t, err)
	assert.Equal(t, task.StatusDone, done.Status)

	// A task kept with no record of who asked takes whoever gives it on.
	again, err := task.Task{Assignee: jin}.Apply(task.MoveAssign, jin, mina)
	require.NoError(t, err)
	assert.Equal(t, jin, again.RequestedBy)
}

func TestTaskAssign_IsEveryPartysButNextAlone(t *testing.T) {
	const boss = "user/boss"
	held := task.Task{Status: task.StatusReview, Assignee: jin, RequestedBy: hana, Accountable: boss, Next: mina}
	for _, who := range []string{jin, hana, boss} {
		_, err := held.Apply(task.MoveAssign, who, "bot/ian")
		assert.NoError(t, err, who)
		assert.Contains(t, held.MovesOf(who), task.MoveAssign, who)
		assert.True(t, held.Writes(who), who)
	}
	for _, who := range []string{mina, "user/other", ""} {
		_, err := held.Apply(task.MoveAssign, who, "bot/ian")
		assert.ErrorIs(t, err, task.ErrParty, who)
		assert.NotContains(t, held.MovesOf(who), task.MoveAssign, who)
		assert.False(t, held.Writes(who), who)
	}
	_, err := held.Apply(task.MoveAssign, hana, "")
	assert.ErrorIs(t, err, task.ErrTo, "a task is not left with nobody to do it")
	_, err = task.New(hana, "")
	assert.ErrorIs(t, err, task.ErrTo)
}

func TestTaskDeletes_IsWhoAskedOrAnswersForIt(t *testing.T) {
	const boss = "user/boss"
	held := task.Task{Assignee: jin, RequestedBy: hana, Accountable: boss, Next: mina}
	assert.True(t, held.Deletes(hana))
	assert.True(t, held.Deletes(boss))
	assert.False(t, held.Deletes(jin))
	assert.False(t, held.Deletes(mina))
	assert.False(t, held.Deletes(""))
}

// Who may delete says who else may, so an assignee cannot name
// themselves accountable and then delete (ADR-0486).
func TestTaskSetsAccountable_IsWhoMayDelete(t *testing.T) {
	const boss = "user/boss"
	held := task.Task{Assignee: jin, RequestedBy: hana, Accountable: boss, Next: mina}
	assert.True(t, held.SetsAccountable(hana))
	assert.True(t, held.SetsAccountable(boss))
	assert.False(t, held.SetsAccountable(jin))
	assert.False(t, held.SetsAccountable(mina))
	assert.False(t, held.SetsAccountable(""))
}

func TestTaskParties_NamesEachOnce(t *testing.T) {
	held := task.Task{Assignee: jin, RequestedBy: hana, Accountable: hana, Next: mina}
	assert.Equal(t, []string{jin, hana, mina}, held.Parties())
	assert.Empty(t, task.Task{}.Parties())
}

func TestTaskMovesOf_AreTheOnesApplyTakes(t *testing.T) {
	assert.Equal(t, []task.Move{task.MoveFinish, task.MoveAssign}, given(task.StatusReview, hana).MovesOf(hana))
	for _, status := range task.Statuses {
		for _, who := range []string{hana, jin, mina, "user/nobody", ""} {
			held := given(status, "")
			if status == task.StatusReview {
				held.Next = mina
			}
			offered := held.MovesOf(who)
			for _, m := range task.Moves {
				if m == task.MoveAssign {
					continue
				}
				_, err := held.Apply(m, who, "")
				assert.Equal(t, err == nil, slices.Contains(offered, m), "%s by %q at %s", m, who, status)
			}
		}
	}
}

func TestTaskMovesOf_OffersNoReturnToOneself(t *testing.T) {
	own := task.Task{Status: task.StatusDoing, Assignee: hana, RequestedBy: hana}
	assert.Contains(t, own.MovesOf(hana), task.MoveAsk)
	assert.NotContains(t, own.MovesOf(hana), task.MoveReturn)
}

func TestTaskAnswered_HandsTheTurnBack(t *testing.T) {
	own := task.Task{Status: task.StatusPlanned, Assignee: hana, RequestedBy: hana}
	asked := own
	asked.Status, asked.Next = task.StatusReview, jin
	tests := []struct {
		name    string
		task    task.Task
		who     string
		askedBy string
		want    task.Task
	}{
		{"whoever the assignee asked", given(task.StatusReview, mina), mina, jin, given(task.StatusPlanned, "")},
		{"the assignee of a task sent with one", given(task.StatusPlanned, ""), jin, hana, given(task.StatusReview, hana)},
		{"the assignee while doing it", given(task.StatusDoing, ""), jin, hana, given(task.StatusReview, hana)},
		{"the assignee another writer asked", given(task.StatusPlanned, ""), jin, mina, given(task.StatusReview, hana)},
		{"the assignee of their own task", own, hana, jin, asked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.task.Answered(tt.who, tt.askedBy)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
	for name, refused := range map[string]struct {
		task    task.Task
		who     string
		askedBy string
		want    error
	}{
		"the assignee their own question":         {given(task.StatusReview, hana), jin, jin, task.ErrParty},
		"whoever sent it their own question":      {given(task.StatusReview, hana), hana, hana, task.ErrParty},
		"the next what the assignee is to answer": {given(task.StatusReview, mina), mina, hana, task.ErrParty},
		"whoever asked for a task not theirs":     {given(task.StatusDoing, ""), hana, mina, task.ErrParty},
		"anyone once it is done":                  {given(task.StatusDone, ""), jin, hana, task.ErrParty},
		"nobody":                                  {given(task.StatusReview, ""), "", jin, task.ErrParty},
		"a task with no assignee":                 {task.Task{}, hana, jin, task.ErrNoAssignee},
	} {
		_, err := refused.task.Answered(refused.who, refused.askedBy)
		assert.ErrorIs(t, err, refused.want, name)
	}
}

func TestTaskWithdrawn_LetsTheAssigneeGoOn(t *testing.T) {
	assert.Equal(t, given(task.StatusDoing, ""), given(task.StatusReview, mina).Withdrawn(jin))
	assert.Equal(t, given(task.StatusPlanned, ""), given(task.StatusPlanned, "").Withdrawn(hana))
	assert.Equal(t, given(task.StatusReview, hana), given(task.StatusReview, hana).Withdrawn(hana))
}

func TestMoveCheckSaid_HoldsWhatTheMoveSays(t *testing.T) {
	ask := &task.Question{Text: "Two minutes?", Buttons: buttons("Yes")}
	require.NoError(t, task.MoveAsk.CheckSaid("", ask))
	require.NoError(t, task.MoveAssign.CheckSaid("", ask))
	require.NoError(t, task.MoveAssign.CheckSaid("", nil))
	require.NoError(t, task.MoveReturn.CheckSaid("not mine to change", nil))
	require.NoError(t, task.MoveFinish.CheckSaid("", nil))

	assert.ErrorIs(t, task.MoveReturn.CheckSaid(" ", nil), task.ErrNote)
	assert.ErrorIs(t, task.MoveAsk.CheckSaid("help", nil), task.ErrNote)
	assert.ErrorIs(t, task.MoveFinish.CheckSaid("", ask), task.ErrNote)
	assert.ErrorIs(t, task.MoveFinish.CheckSaid(strings.Repeat("x", task.MaxNoteRunes+1), nil), task.ErrNote)
	assert.ErrorIs(t, task.MoveAsk.CheckSaid("", &task.Question{}), task.ErrQuestion)
}

func TestParseOrigin_ReadsWhatStringWrites(t *testing.T) {
	for _, s := range []string{
		"chat/m1", "mail/m1", "org-mail/m1", "room/p1/m1", "comment/p1/c1", "page/p1", "page/p1/123:45",
	} {
		o, err := task.ParseOrigin(s)
		require.NoError(t, err, s)
		assert.Equal(t, s, o.String())
	}
	for _, s := range []string{
		"", "chat", "chat/", "chat/a/b", "comment/p1", "page/p1/b/c", "https://example.com", "slack/m1", "chat/a b",
		"chat/" + strings.Repeat("x", 101),
	} {
		_, err := task.ParseOrigin(s)
		assert.ErrorIs(t, err, task.ErrOrigin, s)
	}
}

func TestWhatIsAskedGoesWhenTheTaskLeavesWhoeverHadIt(t *testing.T) {
	doing := task.Task{Status: task.StatusDoing, Assignee: "bot", RequestedBy: "owner"}
	review := task.Task{Status: task.StatusReview, Assignee: "bot", Next: "owner", RequestedBy: "owner"}
	to := func(t task.Task, assignee string) task.Task {
		t.Assignee = assignee
		return t
	}
	planned := review
	planned.Status, planned.Next = task.StatusPlanned, ""

	for name, c := range map[string]struct {
		was, now task.Task
		askedBy  string
		want     bool
	}{
		"another's, given to someone else": {doing, to(doing, "other"), "owner", true},
		"the assignee's, given away":       {review, to(review, "owner"), "bot", true},
		"another's, given to nobody":       {doing, to(doing, ""), "third", true},
		"the assignee's, leaving review":   {review, planned, "bot", true},
		"another's, leaving review":        {review, planned, "third", false},
		"the same assignee again":          {doing, doing, "owner", false},
		"a task with no assignee":          {task.Task{}, doing, "owner", false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, c.was.Withdraws(c.now, c.askedBy))
		})
	}
}
