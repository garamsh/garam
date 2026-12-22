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

func TestTaskCalls_LeavesOutWhatOneGaveOneself(t *testing.T) {
	assert.True(t, given(cowork.StatusPlanned, "").Calls(jin, false))
	assert.False(t, given(cowork.StatusPlanned, "").Calls(hana, false))
	own := cowork.Task{Status: cowork.StatusPlanned, Assignee: hana, RequestedBy: hana}
	assert.Equal(t, cowork.StageYours, own.StageFor(hana))
	assert.False(t, own.Calls(hana, false))
	assert.True(t, own.Calls(hana, true), "a bot asks its owner in the owner's own task")
	own.Status, own.Next = cowork.StatusReview, hana
	assert.True(t, own.Calls(hana, false))
}

func TestTaskApply_AsksWaitsAndFinishes(t *testing.T) {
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
		{cowork.MoveTake, jin, "", given(cowork.StatusDoing, "")},
		{cowork.MoveAsk, jin, mina, given(cowork.StatusReview, mina)},
		{cowork.MoveTake, jin, "", given(cowork.StatusDoing, "")},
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
		{"whoever was asked finishes it", given(cowork.StatusReview, mina), cowork.MoveFinish, mina, "", cowork.ErrTaskParty},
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
	assert.Equal(t, []cowork.Move{cowork.MoveFinish}, given(cowork.StatusReview, hana).MovesOf(hana))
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

func TestTaskAnswered_HandsTheTurnBack(t *testing.T) {
	own := cowork.Task{Status: cowork.StatusPlanned, Assignee: hana, RequestedBy: hana}
	asked := own
	asked.Status, asked.Next = cowork.StatusReview, jin
	tests := []struct {
		name    string
		task    cowork.Task
		who     string
		askedBy string
		want    cowork.Task
	}{
		{"whoever the assignee asked", given(cowork.StatusReview, mina), mina, jin, given(cowork.StatusPlanned, "")},
		{"the assignee of a task sent with one", given(cowork.StatusPlanned, ""), jin, hana, given(cowork.StatusReview, hana)},
		{"the assignee while doing it", given(cowork.StatusDoing, ""), jin, hana, given(cowork.StatusReview, hana)},
		{"the assignee another writer asked", given(cowork.StatusPlanned, ""), jin, mina, given(cowork.StatusReview, hana)},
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
		task    cowork.Task
		who     string
		askedBy string
		want    error
	}{
		"the assignee their own question":         {given(cowork.StatusReview, hana), jin, jin, cowork.ErrTaskParty},
		"whoever sent it their own question":      {given(cowork.StatusReview, hana), hana, hana, cowork.ErrTaskParty},
		"the next what the assignee is to answer": {given(cowork.StatusReview, mina), mina, hana, cowork.ErrTaskParty},
		"whoever asked for a task not theirs":     {given(cowork.StatusDoing, ""), hana, mina, cowork.ErrTaskParty},
		"anyone once it is done":                  {given(cowork.StatusDone, ""), jin, hana, cowork.ErrTaskParty},
		"nobody":                                  {given(cowork.StatusReview, ""), "", jin, cowork.ErrTaskParty},
		"a page nobody was given":                 {cowork.Task{}, hana, jin, cowork.ErrTask},
	} {
		_, err := refused.task.Answered(refused.who, refused.askedBy)
		assert.ErrorIs(t, err, refused.want, name)
	}
}

func TestTaskWithdrawn_LetsTheAssigneeGoOn(t *testing.T) {
	assert.Equal(t, given(cowork.StatusDoing, ""), given(cowork.StatusReview, mina).Withdrawn(jin))
	assert.Equal(t, given(cowork.StatusPlanned, ""), given(cowork.StatusPlanned, "").Withdrawn(hana))
	assert.Equal(t, given(cowork.StatusReview, hana), given(cowork.StatusReview, hana).Withdrawn(hana))
}

func TestMoveCheckSaid_HoldsWhatTheMoveSays(t *testing.T) {
	ask := &cowork.Question{Text: "Two minutes?", Buttons: buttons("Yes")}
	require.NoError(t, cowork.MoveAsk.CheckSaid("", ask))
	require.NoError(t, cowork.MoveAssign.CheckSaid("", ask))
	require.NoError(t, cowork.MoveAssign.CheckSaid("", nil))
	require.NoError(t, cowork.MoveReturn.CheckSaid("not mine to change", nil))
	require.NoError(t, cowork.MoveFinish.CheckSaid("", nil))

	assert.ErrorIs(t, cowork.MoveReturn.CheckSaid(" ", nil), cowork.ErrTaskNote)
	assert.ErrorIs(t, cowork.MoveAsk.CheckSaid("help", nil), cowork.ErrTaskNote)
	assert.ErrorIs(t, cowork.MoveFinish.CheckSaid("", ask), cowork.ErrTaskNote)
	assert.ErrorIs(t, cowork.MoveFinish.CheckSaid(strings.Repeat("x", cowork.MaxTaskNoteRunes+1), nil), cowork.ErrTaskNote)
	assert.ErrorIs(t, cowork.MoveAsk.CheckSaid("", &cowork.Question{}), cowork.ErrQuestion)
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

func TestWhatIsAskedGoesWhenTheTaskLeavesWhoeverHadIt(t *testing.T) {
	doing := cowork.Task{Status: cowork.StatusDoing, Assignee: "bot", RequestedBy: "owner"}
	review := cowork.Task{Status: cowork.StatusReview, Assignee: "bot", Next: "owner", RequestedBy: "owner"}
	to := func(t cowork.Task, assignee string) cowork.Task {
		t.Assignee = assignee
		return t
	}
	planned := review
	planned.Status, planned.Next = cowork.StatusPlanned, ""

	for name, c := range map[string]struct {
		was, now cowork.Task
		askedBy  string
		want     bool
	}{
		"another's, given to someone else": {doing, to(doing, "other"), "owner", true},
		"the assignee's, given away":       {review, to(review, "owner"), "bot", true},
		"another's, given to nobody":       {doing, to(doing, ""), "third", true},
		"the assignee's, leaving review":   {review, planned, "bot", true},
		"another's, leaving review":        {review, planned, "third", false},
		"the same assignee again":          {doing, doing, "owner", false},
		"a page that was no task":          {cowork.Task{}, doing, "owner", false},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, c.was.Withdraws(c.now, c.askedBy))
		})
	}
}
