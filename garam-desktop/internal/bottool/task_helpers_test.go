package bottool_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/tasktool"
	"github.com/garamsh/garam/garam-desktop/internal/bottool"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
	"github.com/garamsh/garam/garam-desktop/internal/personaltask"
)

func TestTaskHelpers_AreNamedToldAndTakenOff(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	ctx := t.Context()

	id, over := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Ship","helpers":["noor"]}`)))

	made, err := tasks.Store.Get(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, []string{"noor"}, made.Helpers)
	assert.Contains(t, sent.happened, "mira noor "+id)
	assert.Contains(t, sent.reached, [2]string{"mira", "noor"})

	sent.happened = nil
	answered(t, s.Call(ctx, call(tasktool.CommentOnTask, `{"id":"`+id+`","body":"half done"}`)))
	assert.Contains(t, sent.happened, "mira noor "+id, "a comment wakes who helps")

	made, err = tasks.Store.Get(ctx, id)
	require.NoError(t, err)
	over = made.LastMove().ID
	before := over
	sent.happened = nil
	_, over = answered(t, s.Call(ctx, call(tasktool.UpdateTask, on(id, over, `,"helpers":[]`))))
	made, err = tasks.Store.Get(ctx, id)
	require.NoError(t, err)
	assert.Empty(t, made.Helpers)
	assert.Empty(t, sent.happened, "who leaves is not woken")

	stale := s.Call(ctx, call(tasktool.UpdateTask, on(id, before, `,"helpers":["noor"]`)))
	assert.True(t, stale.Failed)
	assert.Contains(t, stale.Text, "read it again")
	answered(t, s.Call(ctx, call(tasktool.UpdateTask, on(id, over, `,"helpers":["noor"]`))))
	assert.Equal(t, []string{"mira noor " + id}, sent.happened, "who joins is woken")
}

// A held task names the one it goes to alone, so a helper who would
// wait for the owner is not written to at all.
func TestTaskHelpers_WhoNeedTheOwnersApprovalAreRefused(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	ctx := t.Context()
	sent.hold = true
	id, over := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Mine"}`)))

	for name, c := range map[string]struct{ tool, arguments, says string }{
		"a new task": {tasktool.GiveTask, `{"to":"me","title":"Ship","helpers":["noor"]}`, "needs your owner's approval"},
		"one there":  {tasktool.UpdateTask, on(id, over, `,"helpers":["noor"]`), "needs your owner's approval"},
		"a held one": {tasktool.GiveTask, `{"to":"noor","title":"Ship","helpers":["me"]}`, "cannot keep helpers"},
	} {
		a := s.Call(ctx, call(c.tool, c.arguments))
		assert.True(t, a.Failed, name)
		assert.Contains(t, a.Text, c.says, name)
	}

	assert.Empty(t, heldTasks(t, sent))
	assert.Empty(t, sent.happened)
	all, _, err := tasks.Store.List(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Empty(t, all[0].Helpers)

	sent.owners = "t1"
	answered(t, s.Call(ctx, call(tasktool.UpdateTask, on(id, over, `,"helpers":["noor"]`))))
}

func TestTaskHelpers_AreNoStrangerAndNoBotWithoutAPart(t *testing.T) {
	s, tasks, _, _ := tasksOfMira(t)
	ctx := t.Context()
	id, over := answered(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Mine"}`)))

	for _, who := range []string{"ghost", "reg"} {
		assert.True(t, s.Call(ctx, call(tasktool.UpdateTask, on(id, over, `,"helpers":["`+who+`"]`))).Failed, who)
		assert.True(t, s.Call(ctx, call(tasktool.GiveTask, `{"to":"me","title":"Ship","helpers":["`+who+`"]}`)).Failed, who)
	}

	all, _, err := tasks.Store.List(ctx)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Empty(t, all[0].Helpers)
}

func TestTaskHelpers_AskTheAssigneeAndFinishNothing(t *testing.T) {
	s, tasks, _, sent := tasksOfMira(t)
	ctx := t.Context()
	given, err := tasks.Store.Give(ctx, personaltask.Gift{
		ID: "a", By: participant.OwnerID, To: "noor", Title: "Ship", Helpers: []string{"mira"},
	})
	require.NoError(t, err)
	over := given.LastMove().ID

	read := s.Call(ctx, call(tasktool.ReadTask, `{"id":"a"}`))
	assert.Contains(t, read.Text, "You help with this task")
	assert.True(t, s.Call(ctx, call(tasktool.FinishTask, on("a", over, ""))).Failed)
	assert.True(t, s.Call(ctx, call(tasktool.UpdateTask, on("a", over, `,"helpers":["mira","noor"]`))).Failed)

	answered(t, s.Call(ctx, call(tasktool.AskAboutTask, on("a", over, `,"question":"Which?"`))))

	assert.Contains(t, sent.happened, "mira noor a")
	after, err := tasks.Store.Get(ctx, "a")
	require.NoError(t, err)
	assert.Equal(t, given.Status, after.Status)
	assert.Equal(t, "noor", after.Questions[0].To)
}

// The tasks a bot works refuse a stale move by themselves, whoever
// calls them.
func TestTaskHelpers_AreNotSetOverAMoveThatIsNotTheLast(t *testing.T) {
	_, tasks, _, _ := tasksOfMira(t)
	ctx := t.Context()
	given, err := tasks.Store.Give(ctx, personaltask.Gift{ID: "a", By: participant.OwnerID, To: "mira", Title: "Ship"})
	require.NoError(t, err)
	mira := bottool.PersonalTasks{Store: tasks.Store, People: anyone{}}.As("mira", "")

	_, err = mira.SetHelpers(ctx, "a", "elsewhere", []string{"noor"})
	require.ErrorIs(t, err, tasktool.ErrMoved)

	set, err := mira.SetHelpers(ctx, "a", given.LastMove().ID, []string{"noor"})
	require.NoError(t, err)
	require.Len(t, set.Helpers, 1)
	assert.Equal(t, "noor", set.Helpers[0].ID)
}
