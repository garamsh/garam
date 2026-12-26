//go:build conformance

package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	daemon "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	v1alpha1 "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// steps reports what one task of the bot did as the host.
func (h *host) steps(t *testing.T, name, task string, body any) answered {
	t.Helper()
	return h.call(t, http.MethodPut, v1alpha1.BotsPath+name+v1alpha1.TasksSegment+task+v1alpha1.StepsSuffix, body)
}

// watched reports steps of the bot's task and requires them taken, answering whether they are read.
func (h *host) watched(t *testing.T, name, task string, steps ...daemon.StepContent) bool {
	t.Helper()
	a := h.steps(t, name, task, v1alpha1.StepsReport{Steps: append([]daemon.StepContent{}, steps...)})
	require.Equal(t, http.StatusOK, a.status, a.raw)
	var answer v1alpha1.StepsAnswer
	require.NoError(t, json.Unmarshal([]byte(a.raw), &answer))
	return answer.Watched
}

// messageSteps reads the message's steps as a client of the place does.
func (h *host) messageSteps(t *testing.T, name, message string) daemon.Steps {
	t.Helper()
	var steps daemon.Steps
	fixtureJSON(t, &steps, "message-steps", h.instance, name, message)
	return steps
}

// working is a host whose Bot mira has the task t-1 of the message m-1 in hand.
func working(t *testing.T) *host {
	t.Helper()
	h := newHost(t)
	h.assign(t, "mira")
	run(t, "give-message", h.instance, "mira", "m-1")
	require.Equal(t, http.StatusNoContent, h.task(t, "mira", "t-1", v1alpha1.Task{Summary: "review", Message: "m-1"}).status)
	return h
}

func running(id string) daemon.StepContent {
	return daemon.StepContent{ID: id, Name: "Bash", State: daemon.StepRunning}
}

func stepsTaken(t *testing.T) {
	h, other := working(t), newHost(t)
	other.assign(t, "zora")
	for label, body := range map[string]any{
		"not JSON":             []byte("steps"),
		"no steps":             map[string]any{},
		"a step with no id":    map[string]any{"steps": []any{map[string]any{"state": "running"}}},
		"a state that is none": map[string]any{"steps": []any{map[string]any{"id": "s-1", "state": "waiting"}}},
		"an unknown member":    map[string]any{"steps": []any{}, "message": "the body"},
	} {
		refused := h.steps(t, "mira", "t-1", body)
		assert.Equal(t, http.StatusBadRequest, refused.status, "%s: %s", label, refused.raw)
		assert.Equal(t, v1alpha1.CodeInvalid, refused.code, label)
	}
	refused := h.steps(t, "zora", "t-1", v1alpha1.StepsReport{Steps: []daemon.StepContent{}})
	assert.Equal(t, http.StatusForbidden, refused.status, "another host's bot: %s", refused.raw)
	assert.Equal(t, v1alpha1.CodeUnknownBot, refused.code)
	h.watched(t, "mira", "t-9", running("s-9")) // a task that is not in hand
	assert.Empty(t, h.messageSteps(t, "mira", "m-1").Steps)

	// Control: the report of the task in hand is kept.
	step := running("s-1")
	step.Command = "go test ./..."
	h.watched(t, "mira", "t-1", step)
	kept := h.messageSteps(t, "mira", "m-1")
	require.Len(t, kept.Steps, 1)
	assert.Equal(t, step, kept.Steps[0].StepContent)
	assert.Equal(t, 1, kept.Total)
	assert.False(t, kept.Steps[0].StartedAt.IsZero(), "the place times a step")
	assert.Nil(t, kept.Steps[0].EndedAt)
}

func stepsEnded(t *testing.T) {
	h := working(t)
	printed := running("s-1")
	printed.Output = "one"
	h.watched(t, "mira", "t-1", printed, running("s-2"))
	h.watched(t, "mira", "t-1", running("s-1"))
	assert.Equal(t, "one", h.messageSteps(t, "mira", "m-1").Steps[0].Output, "a report with no output keeps the one held")

	done := printed
	done.State = daemon.StepDone
	h.watched(t, "mira", "t-1", done)
	h.watched(t, "mira", "t-1", running("s-1"))
	require.Equal(t, http.StatusNoContent,
		h.task(t, "mira", "t-1", v1alpha1.Task{Summary: "review", Outcome: daemon.OutcomeDone, Message: "m-1"}).status)
	kept := h.messageSteps(t, "mira", "m-1")
	require.Len(t, kept.Steps, 2)
	assert.Equal(t, daemon.StepDone, kept.Steps[0].State, "an ended step changes no more")
	assert.Equal(t, daemon.StepCancelled, kept.Steps[1].State, "the task's end cancels a running step")
	assert.NotNil(t, kept.Steps[1].EndedAt)
}

func stepsWatched(t *testing.T) {
	h := working(t)
	assert.False(t, h.watched(t, "mira", "t-1", running("s-1")), "nobody read the steps")
	h.messageSteps(t, "mira", "m-1")
	assert.True(t, h.watched(t, "mira", "t-1"), "a read keeps the task watched")
}

func stepsBounded(t *testing.T) {
	h := working(t)
	// A report takes 200 steps, and the server limits how many reports it takes.
	ended := make([]daemon.StepContent, daemon.MaxMessageSteps+1)
	for i := range ended {
		ended[i] = running(fmt.Sprintf("s-%d", i))
		ended[i].State = daemon.StepDone
	}
	h.watched(t, "mira", "t-1", ended[:daemon.MaxMessageSteps]...)
	h.watched(t, "mira", "t-1", ended[daemon.MaxMessageSteps:]...)
	kept := h.messageSteps(t, "mira", "m-1")
	assert.Len(t, kept.Steps, daemon.MaxMessageSteps)
	assert.Equal(t, daemon.MaxMessageSteps+1, kept.Total)
	assert.Equal(t, "s-1", kept.Steps[0].ID, "the oldest ended step went")

	// Running steps too are held to the output a message keeps.
	printing := make([]daemon.StepContent, daemon.MaxStepsOutput/daemon.MaxStepOutput+1)
	for i := range printing {
		printing[i] = running(fmt.Sprintf("r-%d", i))
		printing[i].Output = strings.Repeat("a", daemon.MaxStepOutput)
	}
	h.watched(t, "mira", "t-1", printing...)
	held := 0
	for _, step := range h.messageSteps(t, "mira", "m-1").Steps {
		held += len(step.Output)
	}
	assert.Equal(t, daemon.MaxStepsOutput, held)
}

func stepsStopped(t *testing.T) {
	h := working(t)
	run(t, "give-message", h.instance, "mira", "m-2")
	run(t, "stop-message", h.instance, "mira", "m-2")
	assert.Empty(t, h.current(t).Bots[0].StopMessages, "a message that never began is the place's to end")
	run(t, "stop-message", h.instance, "mira", "m-1")
	assert.Equal(t, []string{"m-1"}, h.current(t).Bots[0].StopMessages)
}
