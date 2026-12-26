package cowork_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/lib/cowork"
)

// errandOf is a task mina does, which hana asked for.
func errandOf(status cowork.Status, next string) cowork.Task {
	return cowork.Task{Status: status, Assignee: mina, RequestedBy: hana, Next: next}
}

func TestTaskErrandStage_SaysWhereTheTaskStandsInEveryState(t *testing.T) {
	const other = "user/other"
	doing := errandOf(cowork.StatusDoing, "")
	tests := []struct {
		state                      cowork.ErrandState
		assignee, requester, third cowork.Stage
	}{
		{cowork.ErrandWaiting, cowork.StageDoing, cowork.StageDoing, cowork.StageDoing},
		{cowork.ErrandWorking, cowork.StageDoing, cowork.StageDoing, cowork.StageDoing},
		{cowork.ErrandAsking, cowork.StageYours, cowork.StageDoing, cowork.StageDoing},
		{cowork.ErrandStopped, cowork.StageYours, cowork.StageDoing, cowork.StageDoing},
		{cowork.ErrandOver, cowork.StageDoing, cowork.StageDoing, cowork.StageDoing},
	}
	require.Len(t, tests, len(cowork.ErrandStates))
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
		task   cowork.Task
		state  cowork.ErrandState
		viewer string
		want   cowork.Stage
	}{
		{"yours while the bot asks", errandOf(cowork.StatusDoing, ""), cowork.ErrandAsking, mina, cowork.StageYours},
		{"delivered once the errand is over", errandOf(cowork.StatusPlanned, ""), cowork.ErrandOver, hana, cowork.StageDelivered},
		{"doing while the errand is not yet taken", errandOf(cowork.StatusPlanned, ""), cowork.ErrandWaiting, mina, cowork.StageDoing},
		{"waiting once the bot returned it", errandOf(cowork.StatusReview, hana), cowork.ErrandOver, mina, cowork.StageWaiting},
		{"yours while the bot asks in review", errandOf(cowork.StatusReview, hana), cowork.ErrandAsking, mina, cowork.StageYours},
		{"yours where the bot stopped in review", errandOf(cowork.StatusReview, hana), cowork.ErrandStopped, mina, cowork.StageYours},
		{"still the turn of whoever review waits on", errandOf(cowork.StatusReview, hana), cowork.ErrandStopped, hana, cowork.StageYours},
		{"waiting and not delivered again where the bot asks before the task was taken", errandOf(cowork.StatusPlanned, ""), cowork.ErrandAsking, hana, cowork.StageWaiting},
		{"waiting and not delivered again where the bot stopped before the task was taken", errandOf(cowork.StatusPlanned, ""), cowork.ErrandStopped, hana, cowork.StageWaiting},
		{"yours for whoever it was returned to", errandOf(cowork.StatusReview, hana), cowork.ErrandWorking, hana, cowork.StageYours},
		{"done", errandOf(cowork.StatusDone, ""), cowork.ErrandWorking, mina, cowork.StageDone},
		{"waiting outside after the bot stopped", errandOf(cowork.StatusWaiting, ""), cowork.ErrandStopped, hana, cowork.StageWaiting},
		{"no errand", errandOf(cowork.StatusPlanned, ""), "", mina, cowork.StageYours},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.task.ErrandStage(tt.state, tt.viewer))
		})
	}
}

func TestTaskErrandCalls_CountsABotThatWaitsOnItsOwner(t *testing.T) {
	own := cowork.Task{Status: cowork.StatusPlanned, Assignee: mina, RequestedBy: mina}
	assert.True(t, own.ErrandCalls(cowork.ErrandAsking, mina, false))
	assert.True(t, own.ErrandCalls(cowork.ErrandStopped, mina, false))
	assert.False(t, own.ErrandCalls(cowork.ErrandStopped, hana, false))
	assert.False(t, own.ErrandCalls(cowork.ErrandWorking, mina, false))
	assert.True(t, own.ErrandCalls(cowork.ErrandWorking, mina, true), "a question put to the assignee")
	assert.False(t, own.ErrandCalls(cowork.ErrandOver, mina, false), "given to oneself and not begun")
	assert.True(t, own.ErrandCalls("", mina, true))
}

func TestTaskErrandCalls_KeepsTheTurnOfWhoeverReviewWaitsOn(t *testing.T) {
	inReview := errandOf(cowork.StatusReview, hana)
	for _, state := range []cowork.ErrandState{cowork.ErrandAsking, cowork.ErrandStopped} {
		assert.True(t, inReview.ErrandCalls(state, mina, false), state)
		assert.True(t, inReview.ErrandCalls(state, hana, false), state)
	}
	assert.False(t, inReview.ErrandCalls(cowork.ErrandWorking, mina, false))
}

func TestTaskEndsErrand_WhereTheTaskLeavesTheAssigneeOrIsDone(t *testing.T) {
	doing := errandOf(cowork.StatusDoing, "")
	tests := []struct {
		name string
		move cowork.Move
		who  string
		to   string
		want bool
	}{
		{"given to someone else", cowork.MoveAssign, hana, jin, true},
		{"given to the assignee again", cowork.MoveAssign, hana, mina, false},
		{"finished", cowork.MoveFinish, mina, "", true},
		{"reported", cowork.MoveProgress, mina, "", false},
		{"returned", cowork.MoveReturn, mina, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			after, err := doing.Apply(tt.move, tt.who, tt.to)
			require.NoError(t, err)
			assert.Equal(t, tt.want, doing.EndsErrand(after))
		})
	}
	assert.True(t, doing.EndsErrand(cowork.Task{}), "given to nobody")
}
