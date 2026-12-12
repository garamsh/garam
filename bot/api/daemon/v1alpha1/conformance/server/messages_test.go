//go:build conformance

package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
)

// since050 skips a test of release 0.5.0 against a daemon that serves an earlier one.
func since050(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 5) {
				t.Skipf("the daemon serves %s %s, before 0.5.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

func messagePath(bot, id string) string { return "/objects/Bot/" + bot + "/messages/" + id }

func give(t *testing.T, bot, id, content string) answer {
	t.Helper()
	body, err := json.Marshal(v1alpha1.NewMessage{Content: content})
	require.NoError(t, err)
	return api(t, http.MethodPut, messagePath(bot, id), body)
}

func messageOf(t *testing.T, bot, id string) v1alpha1.Message {
	t.Helper()
	got := api(t, http.MethodGet, messagePath(bot, id), nil)
	require.Equal(t, http.StatusOK, got.status, got.raw)
	var m v1alpha1.Message
	got.unmarshal(t, &m)
	return m
}

func messagesGiveReadTake(t *testing.T) {
	bot, id := unique("msg"), unique("task")
	putBot(t, bot, "")

	got := give(t, bot, id, "hello")
	require.Equal(t, http.StatusCreated, got.status, got.raw)
	again := give(t, bot, id, "another")
	assert.Equal(t, http.StatusConflict, again.status, again.raw)
	assert.Equal(t, v1alpha1.ErrMessageHeld, again.code, again.raw)

	waiting := messageOf(t, bot, id)
	assert.Equal(t, v1alpha1.MessageWaiting, waiting.State)
	assert.Empty(t, waiting.Outcome)
	assert.Nil(t, waiting.DoneAt)
	early := api(t, http.MethodDelete, messagePath(bot, id), nil)
	assert.Equal(t, http.StatusConflict, early.status, early.raw)
	assert.Equal(t, v1alpha1.ErrMessageNotDone, early.code, early.raw)

	run(t, "message", bot, id, v1alpha1.OutcomeDone, "hello back")
	done := messageOf(t, bot, id)
	assert.Equal(t, v1alpha1.MessageDone, done.State)
	assert.Equal(t, v1alpha1.OutcomeDone, done.Outcome)
	assert.Equal(t, "hello back", done.Result)
	assert.NotNil(t, done.DoneAt)

	taken := api(t, http.MethodDelete, messagePath(bot, id), nil)
	require.Equal(t, http.StatusNoContent, taken.status, taken.raw)
	gone := api(t, http.MethodGet, messagePath(bot, id), nil)
	assert.Equal(t, http.StatusNotFound, gone.status, gone.raw)
	reused := give(t, bot, id, "again")
	assert.Equal(t, http.StatusConflict, reused.status, reused.raw)
	assert.Equal(t, v1alpha1.ErrMessageHeld, reused.code, reused.raw)
}

func messagesRefused(t *testing.T) {
	bot := unique("msg")
	putBot(t, bot, "")

	for name, refused := range map[string]struct {
		got    answer
		status int
		code   string
	}{
		"no such Bot":            {give(t, unique("absent"), "task", "hello"), http.StatusNotFound, v1alpha1.ErrNotFound},
		"a dot-leading id":       {give(t, bot, ".task", "hello"), http.StatusBadRequest, v1alpha1.ErrInvalidRequest},
		"an id of another shape": {give(t, bot, "a%20task", "hello"), http.StatusBadRequest, v1alpha1.ErrInvalidRequest},
		"empty content":          {give(t, bot, "task", ""), http.StatusBadRequest, v1alpha1.ErrInvalidRequest},
	} {
		assert.Equal(t, refused.status, refused.got.status, "%s: %s", name, refused.got.raw)
		assert.Equal(t, refused.code, refused.got.code, "%s: %s", name, refused.got.raw)
	}
	// The control: the same Bot takes a message the rules allow.
	got := give(t, bot, "task", "hello")
	assert.Equal(t, http.StatusCreated, got.status, got.raw)
}

func messagesKeptAndDropped(t *testing.T) {
	bot, done, waiting := unique("msg"), unique("done"), unique("waiting")
	putBot(t, bot, "")
	require.Equal(t, http.StatusCreated, give(t, bot, done, "one").status)
	require.Equal(t, http.StatusCreated, give(t, bot, waiting, "two").status)
	run(t, "message", bot, done, v1alpha1.OutcomeFailed, "it failed")

	run(t, "restart")
	kept := messageOf(t, bot, done)
	assert.Equal(t, v1alpha1.OutcomeFailed, kept.Outcome)
	assert.Equal(t, "it failed", kept.Result)
	assert.Equal(t, v1alpha1.MessageWaiting, messageOf(t, bot, waiting).State)

	deleted := api(t, http.MethodDelete, "/objects/Bot/"+bot, nil)
	require.Less(t, deleted.status, http.StatusMultipleChoices, deleted.raw)
	putBot(t, bot, "")
	for _, id := range []string{done, waiting} {
		got := api(t, http.MethodGet, messagePath(bot, id), nil)
		assert.Equal(t, http.StatusNotFound, got.status, got.raw)
	}
}

// sinceEnvironment skips a test of a message's environment, release 0.8.0's, against a daemon that
// serves an earlier one.
func sinceEnvironment(test func(t *testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		var versions v1alpha1.Versions
		do(t, socket, http.MethodGet, v1alpha1.VersionsPath, nil).unmarshal(t, &versions)
		for _, v := range versions.Versions {
			if v.Version == v1alpha1.Version && !atLeast(v.SpecRelease, 8) {
				t.Skipf("the daemon serves %s %s, before 0.8.0", v.Version, v.SpecRelease)
			}
		}
		test(t)
	}
}

// envValue is the value the environment case gives, which no answer may hold.
const envValue = "conformance-env-value-c03e"

func messagesEnvironment(t *testing.T) {
	bot, id := unique("env"), unique("task")
	putBot(t, bot, "")
	giveWith := func(id string, env map[string]string) answer {
		body, err := json.Marshal(v1alpha1.NewMessage{Content: "hello", Environment: env})
		require.NoError(t, err)
		return api(t, http.MethodPut, messagePath(bot, id), body)
	}

	got := giveWith(id, map[string]string{"API_KEY": envValue})
	require.Equal(t, http.StatusCreated, got.status, got.raw)
	assert.NotContains(t, got.raw, envValue, "the PUT's answer holds no value (MSG-9)")
	read := api(t, http.MethodGet, messagePath(bot, id), nil)
	require.Equal(t, http.StatusOK, read.status, read.raw)
	assert.NotContains(t, read.raw, envValue, "the message's GET holds no value (MSG-9)")
	object := api(t, http.MethodGet, "/objects/Bot/"+bot, nil)
	assert.NotContains(t, object.raw, envValue, "the Bot's object holds no value (MSG-9)")

	for label, env := range map[string]map[string]string{
		"a name with a dash":    {"API-KEY": envValue},
		"a value holding a NUL": {"API_KEY": envValue + "\x00"},
	} {
		refused := giveWith(unique("task"), env)
		assert.Equal(t, http.StatusBadRequest, refused.status, "%s: %s", label, refused.raw)
		assert.Equal(t, v1alpha1.ErrInvalidRequest, refused.code, label)
		assert.NotContains(t, refused.raw, envValue, "%s: the refusal names no value", label)
	}
}
