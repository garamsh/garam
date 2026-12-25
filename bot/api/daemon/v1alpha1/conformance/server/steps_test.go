//go:build conformance

package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// sinceSteps skips a test of release 0.41.0 against a daemon that serves an earlier one.
func sinceSteps(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 41) {
				t.Skipf("the daemon serves %s %s, before 0.41.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

// stepsOf reads the steps of a message with query, which begins with "?" where there is one.
func stepsOf(t *testing.T, bot, id, query string) v1alpha1.Steps {
	t.Helper()
	got := api(t, http.MethodGet, messagePath(bot, id)+"/steps"+query, nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var steps v1alpha1.Steps
	got.unmarshal(t, &steps)
	return steps
}

func after(revision int64) string { return fmt.Sprintf("?after=%d&wait=0", revision) }

// working gives a new Bot a message and begins its task.
func working(t *testing.T) (bot, id string) {
	t.Helper()
	bot, id = unique("steps"), unique("task")
	putBot(t, bot, "")
	require.Equal(t, http.StatusCreated, give(t, bot, id, "hello").status)
	run(t, "task", "start", bot, "answer", "--message", id)
	return bot, id
}

func stepsFollowATask(t *testing.T) {
	bot, id := working(t)
	assert.Empty(t, stepsOf(t, bot, id, "?wait=0").Steps)
	assert.Nil(t, messageOf(t, bot, id).NewsAt)

	run(t, "step", bot, "s1", v1alpha1.StepRunning)
	first := stepsOf(t, bot, id, "?wait=0")
	require.Len(t, first.Steps, 1)
	assert.Equal(t, 1, first.Total)
	assert.Equal(t, v1alpha1.StepRunning, first.Steps[0].State)
	assert.Nil(t, first.Steps[0].EndedAt)
	assert.NotNil(t, messageOf(t, bot, id).NewsAt)
	quiet := stepsOf(t, bot, id, fmt.Sprintf("?after=%d&wait=1", first.Revision))
	assert.Empty(t, quiet.Steps)
	assert.Equal(t, first.Revision, quiet.Revision)

	run(t, "step", bot, "s1", v1alpha1.StepDone, "the", "output")
	run(t, "step", bot, "s2", v1alpha1.StepRunning)
	next := stepsOf(t, bot, id, after(first.Revision))
	require.Len(t, next.Steps, 2)
	assert.Greater(t, next.Revision, first.Revision)
	assert.Equal(t, "the output", next.Steps[0].Output)
	assert.NotNil(t, next.Steps[0].EndedAt)

	run(t, "task", "end", bot, v1alpha1.OutcomeDone)
	ended := stepsOf(t, bot, id, after(next.Revision))
	require.Len(t, ended.Steps, 1)
	assert.Equal(t, "s2", ended.Steps[0].ID)
	assert.Equal(t, v1alpha1.StepCancelled, ended.Steps[0].State)

	run(t, "message", bot, id, v1alpha1.OutcomeDone, "done")
	run(t, "restart")
	kept := stepsOf(t, bot, id, "?wait=0")
	require.Len(t, kept.Steps, 2)
	assert.Equal(t, "the output", kept.Steps[0].Output)

	ahead := stepsOf(t, bot, id, after(kept.Revision+100))
	assert.Len(t, ahead.Steps, 2)
}

func stepsGoWithTheirMessage(t *testing.T) {
	for name, gone := range map[string]func(t *testing.T, bot, id string){
		"taken": func(t *testing.T, bot, id string) {
			require.Equal(t, http.StatusNoContent, api(t, http.MethodDelete, messagePath(bot, id), nil).status)
		},
		"forgotten": func(t *testing.T, bot, id string) {
			require.Equal(t, http.StatusNoContent, forget(t, bot, id).status)
		},
	} {
		bot, id := working(t)
		run(t, "step", bot, "s1", v1alpha1.StepDone, "output")
		run(t, "task", "end", bot, v1alpha1.OutcomeDone)
		run(t, "message", bot, id, v1alpha1.OutcomeDone, "done")
		gone(t, bot, id)
		got := api(t, http.MethodGet, messagePath(bot, id)+"/steps?wait=0", nil)
		assert.Equal(t, http.StatusNotFound, got.status, "%s: %s", name, got.raw)
	}
}

func stepsWakeNoWatch(t *testing.T) {
	bot, _ := working(t)
	cursor := stateOf(t).Cursor
	run(t, "step", bot, "s1", v1alpha1.StepRunning)
	woken, got := changes(t, cursor, 1)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	_, count := changeOf(woken, v1alpha1.ChangeObject, v1alpha1.KindBot+"/"+bot)
	assert.Zero(t, count, got.raw)
}

func stepsRefused(t *testing.T) {
	bot, id := working(t)
	for name, path := range map[string]string{
		"no such message":    messagePath(bot, "absent") + "/steps?wait=0",
		"a wait past 50":     messagePath(bot, id) + "/steps?wait=51",
		"after not a number": messagePath(bot, id) + "/steps?after=x&wait=0",
	} {
		got := api(t, http.MethodGet, path, nil)
		assert.GreaterOrEqual(t, got.status, http.StatusBadRequest, "%s: %s", name, got.raw)
		assert.Less(t, got.status, http.StatusInternalServerError, "%s: %s", name, got.raw)
	}
	absent := api(t, http.MethodPost, messagePath(bot, "absent")+"/stop", nil)
	assert.Equal(t, http.StatusNotFound, absent.status, absent.raw)
}

func stopEndsAWaitingMessageAlone(t *testing.T) {
	bot, stopped, next := unique("steps"), unique("task"), unique("task")
	putBot(t, bot, "")
	require.Equal(t, http.StatusCreated, give(t, bot, stopped, "one").status)
	require.Equal(t, http.StatusCreated, give(t, bot, next, "two").status)

	for range 2 {
		got := api(t, http.MethodPost, messagePath(bot, stopped)+"/stop", nil)
		require.Equal(t, http.StatusOK, got.status, got.raw)
		var m v1alpha1.Message
		got.unmarshal(t, &m)
		assert.Equal(t, v1alpha1.MessageDone, m.State)
		assert.Equal(t, v1alpha1.OutcomeCancelled, m.Outcome)
		assert.Empty(t, m.Result)
	}
	assert.Equal(t, v1alpha1.MessageWaiting, messageOf(t, bot, next).State)

	run(t, "task", "start", bot, "answer", "--message", next)
	got := api(t, http.MethodPost, messagePath(bot, next)+"/stop", nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	assert.Equal(t, v1alpha1.MessageWaiting, messageOf(t, bot, next).State, "a task that began is its host's to stop")
}
