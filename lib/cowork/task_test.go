package cowork_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

const (
	hana = "user/hana"
	jin  = "bot/jin"
	mina = "user/mina"
)

func given(status cowork.Status, next string) cowork.Task {
	return cowork.Task{Status: status, Assignee: jin, RequestedBy: hana, Next: next}
}

func TestTaskStageFor_SaysWhoseTurnItIs(t *testing.T) {
	tests := []struct {
		name   string
		task   cowork.Task
		viewer string
		want   cowork.Stage
	}{
		{"given to someone else", given(cowork.StatusPlanned, ""), hana, cowork.StageDelivered},
		{"given to the viewer", given(cowork.StatusPlanned, ""), jin, cowork.StageYours},
		{"given with no status set", given("", ""), hana, cowork.StageDelivered},
		{"being done", given(cowork.StatusDoing, ""), jin, cowork.StageDoing},
		{"waiting on something outside", given(cowork.StatusWaiting, ""), hana, cowork.StageWaiting},
		{"in review on the viewer", given(cowork.StatusReview, hana), hana, cowork.StageYours},
		{"in review on someone else", given(cowork.StatusReview, mina), hana, cowork.StageWaiting},
		{"in review on nobody", given(cowork.StatusReview, ""), hana, cowork.StageWaiting},
		{"in review on nobody, seen by nobody", given(cowork.StatusReview, ""), "", cowork.StageWaiting},
		{"done", given(cowork.StatusDone, ""), jin, cowork.StageDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.task.StageFor(tt.viewer))
		})
	}
}

func TestTaskApply_AsksAnswersAndFinishes(t *testing.T) {
	task, err := cowork.Task{}.Apply(cowork.MoveAssign, hana, jin)
	require.NoError(t, err)
	assert.Equal(t, given(cowork.StatusPlanned, ""), task)

	steps := []struct {
		move cowork.Move
		who  string
		to   string
		want cowork.Task
	}{
		{cowork.MoveTake, jin, "", given(cowork.StatusDoing, "")},
		{cowork.MoveProgress, jin, "", given(cowork.StatusDoing, "")},
		{cowork.MoveAsk, jin, "", given(cowork.StatusReview, hana)},
		{cowork.MoveAnswer, hana, "", given(cowork.StatusPlanned, "")},
		{cowork.MoveAsk, jin, mina, given(cowork.StatusReview, mina)},
		{cowork.MoveAnswer, mina, "", given(cowork.StatusPlanned, "")},
		{cowork.MoveWait, jin, "", given(cowork.StatusWaiting, "")},
		{cowork.MoveReturn, jin, "", given(cowork.StatusReview, hana)},
		{cowork.MoveFinish, hana, "", given(cowork.StatusDone, "")},
		{cowork.MoveReopen, hana, "", given(cowork.StatusPlanned, "")},
	}
	for _, s := range steps {
		task, err = task.Apply(s.move, s.who, s.to)
		require.NoError(t, err, s.move)
		assert.Equal(t, s.want, task, s.move)
	}
}

func TestTaskApply_RefusesAMoveThatIsNotTheirs(t *testing.T) {
	self := cowork.Task{Status: cowork.StatusDoing, Assignee: hana, RequestedBy: hana}
	tests := []struct {
		name string
		task cowork.Task
		move cowork.Move
		who  string
		to   string
		want error
	}{
		{"a page nobody was given", cowork.Task{RequestedBy: hana}, cowork.MoveFinish, hana, "", cowork.ErrTask},
		{"the requester takes it up", given(cowork.StatusPlanned, ""), cowork.MoveTake, hana, "", cowork.ErrTaskParty},
		{"a stranger finishes it", given(cowork.StatusDoing, ""), cowork.MoveFinish, mina, "", cowork.ErrTaskParty},
		{"nobody finishes it", given(cowork.StatusDoing, ""), cowork.MoveFinish, "", "", cowork.ErrTaskParty},
		{"the assignee answers their own ask", given(cowork.StatusReview, hana), cowork.MoveAnswer, jin, "", cowork.ErrTaskParty},
		{"whoever was asked finishes it", given(cowork.StatusReview, mina), cowork.MoveFinish, mina, "", cowork.ErrTaskParty},
		{"an answer to nothing", given(cowork.StatusDoing, ""), cowork.MoveAnswer, hana, "", cowork.ErrTaskMove},
		{"a done task taken up", given(cowork.StatusDone, ""), cowork.MoveTake, jin, "", cowork.ErrTaskMove},
		{"an unknown move", given(cowork.StatusDoing, ""), "steal", jin, "", cowork.ErrTaskMove},
		{"an ask of oneself", given(cowork.StatusDoing, ""), cowork.MoveAsk, jin, jin, cowork.ErrTaskTo},
		{"a return to oneself", self, cowork.MoveReturn, hana, "", cowork.ErrTaskTo},
		{"a take that names someone", given(cowork.StatusPlanned, ""), cowork.MoveTake, jin, mina, cowork.ErrTaskTo},
		{"an assign to nobody", given(cowork.StatusPlanned, ""), cowork.MoveAssign, hana, "", cowork.ErrTaskTo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.task.Apply(tt.move, tt.who, tt.to)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestTaskAssign_KeepsWhoFirstAskedAndATaskThatIsDone(t *testing.T) {
	moved, err := given(cowork.StatusReview, hana).Apply(cowork.MoveAssign, mina, "bot/ian")
	require.NoError(t, err)
	assert.Equal(t, cowork.Task{Status: cowork.StatusPlanned, Assignee: "bot/ian", RequestedBy: hana}, moved)

	done, err := given(cowork.StatusDone, "").Apply(cowork.MoveAssign, mina, "bot/ian")
	require.NoError(t, err)
	assert.Equal(t, cowork.StatusDone, done.Status)

	// A page that names a requester and no assignee is no task: whoever
	// gives it now is the one who asks.
	again, err := cowork.Task{RequestedBy: hana}.Apply(cowork.MoveAssign, mina, jin)
	require.NoError(t, err)
	assert.Equal(t, mina, again.RequestedBy)
}

func TestTaskMovesOf_AreTheOnesApplyTakes(t *testing.T) {
	assert.Equal(t, []cowork.Move{cowork.MoveAnswer, cowork.MoveFinish}, given(cowork.StatusReview, hana).MovesOf(hana))
	for _, status := range cowork.Statuses {
		for _, who := range []string{hana, jin, mina, "user/nobody", ""} {
			task := given(status, "")
			if status == cowork.StatusReview {
				task.Next = mina
			}
			offered := task.MovesOf(who)
			for _, m := range cowork.Moves {
				if m == cowork.MoveAssign {
					continue
				}
				_, err := task.Apply(m, who, "")
				assert.Equal(t, err == nil, slices.Contains(offered, m), "%s by %q at %s", m, who, status)
			}
		}
	}
}

func TestTaskMovesOf_OffersNoReturnToOneself(t *testing.T) {
	own := cowork.Task{Status: cowork.StatusDoing, Assignee: hana, RequestedBy: hana}
	assert.Contains(t, own.MovesOf(hana), cowork.MoveAsk)
	assert.NotContains(t, own.MovesOf(hana), cowork.MoveReturn)
}

func TestTaskMaySetNext_IsAPartys(t *testing.T) {
	task := given(cowork.StatusReview, mina)
	task.Accountable = "user/lead"
	for _, who := range []string{hana, jin, mina, "user/lead"} {
		assert.True(t, task.MaySetNext(who), who)
	}
	for _, who := range []string{"user/nobody", ""} {
		assert.False(t, task.MaySetNext(who), who)
	}
}

func TestMoveCheckSaid_HoldsWhatTheMoveSays(t *testing.T) {
	ask := &cowork.Ask{Question: "Two minutes or thirty seconds?", Options: []string{"Two minutes", "Thirty seconds"}}
	require.NoError(t, cowork.MoveAsk.CheckSaid("", ask))
	require.NoError(t, cowork.MoveReturn.CheckSaid("not mine to change", nil))
	require.NoError(t, cowork.MoveFinish.CheckSaid("", nil))

	tests := []struct {
		name string
		move cowork.Move
		note string
		ask  *cowork.Ask
	}{
		{"a return with no reason", cowork.MoveReturn, " ", nil},
		{"an answer that says nothing", cowork.MoveAnswer, "", nil},
		{"an ask with no question", cowork.MoveAsk, "help", nil},
		{"a question on a finish", cowork.MoveFinish, "", ask},
		{"a note too long", cowork.MoveFinish, strings.Repeat("x", cowork.MaxTaskNoteRunes+1), nil},
		{"a question on two lines", cowork.MoveAsk, "", &cowork.Ask{Question: "one\ntwo"}},
		{"five answers", cowork.MoveAsk, "", &cowork.Ask{Question: "which?", Options: []string{"1", "2", "3", "4", "5"}}},
		{"one answer twice", cowork.MoveAsk, "", &cowork.Ask{Question: "which?", Options: []string{"1", "1"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t, tt.move.CheckSaid(tt.note, tt.ask), cowork.ErrTaskNote)
		})
	}
}

func TestParseOrigin_ReadsWhatStringWrites(t *testing.T) {
	for _, s := range []string{
		"chat/m1", "mail/m1", "org-mail/m1", "room/p1/m1", "comment/p1/c1", "page/p1", "page/p1/123:45",
	} {
		o, err := cowork.ParseOrigin(s)
		require.NoError(t, err, s)
		assert.Equal(t, s, o.String())
	}
	for _, s := range []string{
		"", "chat", "chat/", "chat/a/b", "comment/p1", "page/p1/b/c", "https://example.com", "slack/m1", "chat/a b",
		"chat/" + strings.Repeat("x", 101),
	} {
		_, err := cowork.ParseOrigin(s)
		assert.ErrorIs(t, err, cowork.ErrOrigin, s)
	}
}
