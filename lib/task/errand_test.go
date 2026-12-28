package task_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/task"
)

// errandOf is a task mina does, which hana asked for.
func errandOf(status task.Status, next string) task.Task {
	return task.Task{Status: status, Assignee: mina, RequestedBy: hana, Next: next}
}

func TestTaskErrandStage_SaysWhereTheTaskStandsInEveryState(t *testing.T) {
	const other = "user/other"
	doing := errandOf(task.StatusDoing, "")
	tests := []struct {
		state                      task.ErrandState
		assignee, requester, third task.Stage
	}{
		{task.ErrandWaiting, task.StageDoing, task.StageDoing, task.StageDoing},
		{task.ErrandWorking, task.StageDoing, task.StageDoing, task.StageDoing},
		{task.ErrandAsking, task.StageYours, task.StageDoing, task.StageDoing},
		{task.ErrandStopped, task.StageYours, task.StageDoing, task.StageDoing},
		{task.ErrandOver, task.StageDoing, task.StageDoing, task.StageDoing},
	}
	require.Len(t, tests, len(task.ErrandStates))
	for _, tt := range tests {
		t.Run(string(tt.state), func(t *testing.T) {
			assert.Equal(t, tt.assignee, doing.ErrandStage(tt.state, mina))
			assert.Equal(t, tt.requester, doing.ErrandStage(tt.state, hana))
			assert.Equal(t, tt.third, doing.ErrandStage(tt.state, other))
		})
	}
}

func TestTaskErrandStage_GivesEveryStage(t *testing.T) {
	tests := []struct {
		name   string
		task   task.Task
		state  task.ErrandState
		viewer string
		want   task.Stage
	}{
		{"yours while the bot asks", errandOf(task.StatusDoing, ""), task.ErrandAsking, mina, task.StageYours},
		{"delivered once the errand is over", errandOf(task.StatusPlanned, ""), task.ErrandOver, hana, task.StageDelivered},
		{"doing while the errand is not yet taken", errandOf(task.StatusPlanned, ""), task.ErrandWaiting, mina, task.StageDoing},
		{"waiting once the bot returned it", errandOf(task.StatusReview, hana), task.ErrandOver, mina, task.StageWaiting},
		{"yours while the bot asks in review", errandOf(task.StatusReview, hana), task.ErrandAsking, mina, task.StageYours},
		{"yours where the bot stopped in review", errandOf(task.StatusReview, hana), task.ErrandStopped, mina, task.StageYours},
		{"still the turn of whoever review waits on", errandOf(task.StatusReview, hana), task.ErrandStopped, hana, task.StageYours},
		{"waiting and not delivered again where the bot asks before the task was taken", errandOf(task.StatusPlanned, ""), task.ErrandAsking, hana, task.StageWaiting},
		{"waiting and not delivered again where the bot stopped before the task was taken", errandOf(task.StatusPlanned, ""), task.ErrandStopped, hana, task.StageWaiting},
		{"yours for whoever it was returned to", errandOf(task.StatusReview, hana), task.ErrandWorking, hana, task.StageYours},
		{"done", errandOf(task.StatusDone, ""), task.ErrandWorking, mina, task.StageDone},
		{"waiting outside after the bot stopped", errandOf(task.StatusWaiting, ""), task.ErrandStopped, hana, task.StageWaiting},
		{"no errand", errandOf(task.StatusPlanned, ""), "", mina, task.StageYours},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.task.ErrandStage(tt.state, tt.viewer))
		})
	}
}

func TestTaskErrandCalls_CountsABotThatWaitsOnItsOwner(t *testing.T) {
	own := task.Task{Status: task.StatusPlanned, Assignee: mina, RequestedBy: mina}
	assert.True(t, own.ErrandCalls(task.ErrandAsking, mina, false))
	assert.True(t, own.ErrandCalls(task.ErrandStopped, mina, false))
	assert.False(t, own.ErrandCalls(task.ErrandStopped, hana, false))
	assert.False(t, own.ErrandCalls(task.ErrandWorking, mina, false))
	assert.True(t, own.ErrandCalls(task.ErrandWorking, mina, true), "a question put to the assignee")
	assert.False(t, own.ErrandCalls(task.ErrandOver, mina, false), "given to oneself and not begun")
	assert.True(t, own.ErrandCalls("", mina, true))
}

func TestTaskErrandCalls_KeepsTheTurnOfWhoeverReviewWaitsOn(t *testing.T) {
	inReview := errandOf(task.StatusReview, hana)
	for _, state := range []task.ErrandState{task.ErrandAsking, task.ErrandStopped} {
		assert.True(t, inReview.ErrandCalls(state, mina, false), state)
		assert.True(t, inReview.ErrandCalls(state, hana, false), state)
	}
	assert.False(t, inReview.ErrandCalls(task.ErrandWorking, mina, false))
}

func TestTaskEndsErrand_WhereTheTaskLeavesTheAssigneeOrIsDone(t *testing.T) {
	doing := errandOf(task.StatusDoing, "")
	tests := []struct {
		name string
		move task.Move
		who  string
		to   string
		want bool
	}{
		{"given to someone else", task.MoveAssign, hana, jin, true},
		{"given to the assignee again", task.MoveAssign, hana, mina, false},
		{"finished", task.MoveFinish, mina, "", true},
		{"reported", task.MoveProgress, mina, "", false},
		{"returned", task.MoveReturn, mina, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after, err := doing.Apply(tt.move, tt.who, tt.to)
			require.NoError(t, err)
			assert.Equal(t, tt.want, doing.EndsErrand(after))
		})
	}
	assert.True(t, doing.EndsErrand(task.Task{}), "given to nobody")
}
