package acpadapter_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
)

const (
	oneChat   = "0b6f3f0e-5c1c-4a53-9d2e-1f7f6a0c1a11"
	otherChat = "7d1b7f52-2a0e-4c0b-8a77-62d1f0b9e222"
)

// turn runs a turn of conversation and answers what the agent saw and whether it was begun anew.
func (r *rig) turn(conversation, task string) (agentSeen, bool) {
	r.t.Helper()
	events := r.runWith("s", v1alpha1.TaskRequest{ID: task, Conversation: conversation, Input: []v1alpha1.Input{{Text: askEnv}}})
	var seen agentSeen
	require.NoError(r.t, json.Unmarshal([]byte(said(r.t, events)), &seen))

	return seen, events[0].Type == v1alpha1.EventConversationStarted
}

func TestAdapter_AConversationIsLoadedForItsNextTurnByALaterAdapterToo(t *testing.T) {
	root := t.TempDir()
	r := homeRig(t, root)
	r.start("s", r.spec)
	first, began := r.turn(oneChat, "one")
	assert.True(t, began)
	assert.Empty(t, first.Loaded)

	r = homeRig(t, root)
	r.start("s", r.spec)
	second, began := r.turn(oneChat, "two")

	assert.False(t, began)
	assert.Equal(t, "fake-session", second.Loaded)
	assert.Equal(t, first.Cwd, second.Cwd)
	assert.Contains(t, second.Prompt[0], "I am Mira.", "session/load takes no system prompt, so the SOUL goes before the input")
	other, began := r.turn(otherChat, "three")
	assert.True(t, began)
	assert.Empty(t, other.Loaded)
	assert.NotEqual(t, first.Cwd, other.Cwd)
}

func TestAdapter_AConversationTheAgentCannotLoadStartsAnew(t *testing.T) {
	r := homeRig(t, t.TempDir(), fakeNoLoad+"=1")
	r.start("s", r.spec)
	r.turn(oneChat, "one")

	second, began := r.turn(oneChat, "two")

	assert.True(t, began)
	assert.Empty(t, second.Loaded)
}

func TestAdapter_AConversationWhoseFirstTurnFailedBeginsWithTheNext(t *testing.T) {
	root := t.TempDir()
	r := homeRig(t, root)
	r.start("s", r.spec)
	failed := r.runWith("s", v1alpha1.TaskRequest{ID: "one", Conversation: oneChat, Earlier: "earlier: plum", Input: []v1alpha1.Input{{Text: askError}}})
	require.Equal(t, v1alpha1.OutcomeFailed, done(t, failed).Outcome)
	assert.NotEqual(t, v1alpha1.EventConversationStarted, failed[0].Type)

	events := r.runWith("s", v1alpha1.TaskRequest{ID: "two", Conversation: oneChat, Earlier: "earlier: plum", Input: []v1alpha1.Input{{Text: askEnv}}})

	assert.Equal(t, v1alpha1.EventConversationStarted, events[0].Type)
	var seen agentSeen
	require.NoError(t, json.Unmarshal([]byte(said(t, events)), &seen))
	assert.Empty(t, seen.Loaded)
	assert.Equal(t, []string{"earlier: plum", askEnv}, seen.Prompt)
}

func TestAdapter_ForgettingAConversationDeletesTheAgentsSession(t *testing.T) {
	root := t.TempDir()
	r := homeRig(t, root)
	r.start("s", r.spec)
	r.turn(oneChat, "one")
	require.FileExists(t, filepath.Join(root, ".home", "fake-session"))

	status, body := r.do(http.MethodPost, "sessions/s/conversations/"+oneChat+"/forget", nil)

	require.Equal(t, http.StatusNoContent, status, string(body))
	assert.NoFileExists(t, filepath.Join(root, ".home", "fake-session"))
	left, _ := filepath.Glob(filepath.Join(root, "conversations", "*"))
	assert.Empty(t, left)
	_, began := r.turn(oneChat, "two")
	assert.True(t, began)
}

func TestAdapter_WhatWasSaidEarlierIsGivenOnlyWhereTheConversationBegins_CONV4(t *testing.T) {
	for name, c := range map[string]struct {
		env    []string
		begins bool
	}{
		"an agent that loads one":  {},
		"an agent that loads none": {env: []string{fakeNoLoad + "=1"}, begins: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := homeRig(t, t.TempDir(), c.env...)
			r.start("s", r.spec)
			prompt := func(task, earlier string) []string {
				events := r.runWith("s", v1alpha1.TaskRequest{ID: task, Conversation: oneChat, Earlier: earlier, Input: []v1alpha1.Input{{Text: askEnv}}})
				var seen agentSeen
				require.NoError(t, json.Unmarshal([]byte(said(t, events)), &seen))
				return seen.Prompt
			}

			assert.Equal(t, []string{"earlier: plum", askEnv}, prompt("one", "earlier: plum"))
			second := prompt("two", "earlier: pear")
			assert.Equal(t, c.begins, slices.Contains(second, "earlier: pear"))
			assert.Equal(t, askEnv, second[len(second)-1])
		})
	}
}
