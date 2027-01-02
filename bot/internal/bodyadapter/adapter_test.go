package bodyadapter_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/api/agent/v1alpha1/conformance"
)

func jsonNumber(n uint64) string { return strconv.FormatUint(n, 10) }

func TestAdapter_PassesTheConformanceSuite(t *testing.T) {
	r := newRig(t)
	spec := r.spec
	// The suite's tasks name no conversation, which is a session without a home.
	spec.Home = nil

	conformance.Run(t, conformance.Subject{BaseURL: r.url, Token: token, Session: spec, Origin: v1alpha1.OriginPerson, Timeout: time.Minute})
}

func TestAdapter_EndsATaskWithTheAnswerToItsInput(t *testing.T) {
	r := newRig(t)
	r.session("s")

	r.give("s", "one", chat, "run echo hello")
	events, end := r.done("s", "one")

	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.Equal(t, "done\nheard: From a person:\nexit 0: hello", messages(events))
	var call *v1alpha1.ToolCall
	var result *v1alpha1.ToolResult
	for _, e := range events {
		if e.Call != nil {
			call = e.Call
		}
		if e.Result != nil {
			result = e.Result
		}
	}
	require.NotNil(t, call)
	assert.Equal(t, v1alpha1.ToolKindCommand, call.Kind)
	assert.JSONEq(t, `{"command":"echo hello"}`, string(call.Input))
	require.NotNil(t, result)
	assert.Equal(t, call.ID, result.ID)
	assert.Equal(t, "hello\n", result.Output)
	require.NotNil(t, result.ExitCode)
	assert.Zero(t, *result.ExitCode)
}

func TestAdapter_GivesATaskGivenAgainTheSameInput(t *testing.T) {
	r := newRig(t)
	r.session("s")
	line := "run echo once >> " + filepath.Join(r.work, "runs")
	r.give("s", "one", chat, line)
	_, first := r.done("s", "one")
	require.Equal(t, v1alpha1.OutcomeCompleted, first.Outcome, first.Reason)
	r.idle("s")

	// A new session, as after a start of the adapter, is given the task again, with more of what came
	// before than the first time.
	require.Equal(t, http.StatusNoContent, r.call(http.MethodDelete, "sessions/s", nil, nil))
	r.session("again")
	task := v1alpha1.TaskRequest{ID: "one", Conversation: chat, Earlier: "We talked before.",
		Input: []v1alpha1.Input{{Text: line, From: "a person", Origin: v1alpha1.OriginPerson}}}
	require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/again/tasks", task, nil))
	events, second := r.done("again", "one")

	assert.Equal(t, v1alpha1.OutcomeCompleted, second.Outcome, second.Reason)
	assert.Contains(t, messages(events), "done\n")
	assert.Len(t, r.heard(), 1)
	ran, err := os.ReadFile(filepath.Join(r.work, "runs"))
	require.NoError(t, err)
	assert.Equal(t, "once\n", string(ran))
}

func TestAdapter_GoesOnWithATaskWhereTheCoreEndsInTheMiddle(t *testing.T) {
	r := newRig(t)
	r.session("s")
	started := filepath.Join(r.work, "started")
	r.give("s", "one", chat, "run touch "+started+"; sleep 1\nrun echo after")
	require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 10*time.Second, 10*time.Millisecond)

	r.stop()
	r.startBody()
	events, end := r.done("s", "one")

	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.Contains(t, messages(events), "after")
}

func TestAdapter_FailsTheTaskOfACoreThatDoesNotAnswer(t *testing.T) {
	r := newRig(t)
	r.session("s")
	started := filepath.Join(r.work, "started")
	r.give("s", "one", chat, "run touch "+started+"; sleep 10")
	require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 10*time.Second, 10*time.Millisecond)

	r.stop()
	_, end := r.done("s", "one")

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Equal(t, "the body does not answer", end.Reason)
	select {
	case <-r.hung:
	case <-time.After(10 * time.Second):
		t.Fatal("the hung body was not told")
	}
}

func TestAdapter_HaltsTheBodyToEndWhatATaskLeft(t *testing.T) {
	r := newRig(t)
	r.session("s")

	r.give("s", "one", chat, "say hello")
	_, end := r.done("s", "one")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	r.idle("s")

	// The processes are ended while the body is halted, and the body goes on after.
	assert.Equal(t, []bool{true}, r.computer.ends())
	var halts []bool
	for _, e := range r.record() {
		if halt := e.GetHalt(); halt != nil {
			halts = append(halts, halt.GetHalted())
		}
	}
	assert.Equal(t, []bool{true, false}, halts)
}

func TestAdapter_LetsABodyGoOnThatWentBetweenItsHaltAndItsResume(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	r.done("s", "one")
	r.idle("s")
	// What an adapter leaves that ends after halting the body and before resuming it, with the body.
	_, err := r.body.Halt(t.Context(), &bodyv1.HaltRequest{Reason: "The task has ended."})
	require.NoError(t, err)
	r.stop()
	r.startBody()

	r.give("s", "two", chat, "say still here")
	_, end := r.done("s", "two")

	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	// Once at the end of each task, and once for the halt that was left, each while the body was halted.
	r.idle("s")
	assert.Equal(t, []bool{true, true, true}, r.computer.ends())
}

func TestAdapter_LiftsNoHaltOfAnotherReason(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	r.done("s", "one")
	r.idle("s")
	halted, err := r.body.Halt(t.Context(), &bodyv1.HaltRequest{Reason: "A person stopped the body."})
	require.NoError(t, err)

	r.give("s", "two", chat, "say still here")
	require.Eventually(t, func() bool { return len(r.watched().told()) == 2 }, 10*time.Second, 20*time.Millisecond)

	answer, err := r.body.GetStatus(t.Context(), &bodyv1.GetStatusRequest{})
	require.NoError(t, err)
	assert.True(t, answer.GetStatus().GetHalt().GetHalted())
	assert.Equal(t, halted.GetNumber(), answer.GetStatus().GetHalt().GetNumber())
	// The body answers nothing while halted, so the turn is stopped.
	require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks/two/stop", nil, nil))
	_, end := r.done("s", "two")
	assert.Equal(t, v1alpha1.OutcomeStopped, end.Outcome, end.Reason)
}

func TestAdapter_StartsNoStepOfAStoppedTask(t *testing.T) {
	r := newRig(t)
	r.session("s")
	started, after := filepath.Join(r.work, "started"), filepath.Join(r.work, "after")
	r.give("s", "one", chat, "run touch "+started+"; sleep 2\nrun touch "+after)
	require.Eventually(t, func() bool { _, err := os.Stat(started); return err == nil }, 10*time.Second, 10*time.Millisecond)

	require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks/one/stop", nil, nil))
	_, end := r.done("s", "one")
	assert.Equal(t, v1alpha1.OutcomeStopped, end.Outcome)
	r.idle("s")
	r.give("s", "two", chat, "say still here")
	_, next := r.done("s", "two")

	assert.Equal(t, v1alpha1.OutcomeCompleted, next.Outcome, next.Reason)
	assert.NoFileExists(t, after)
	// The halt at the task's end would stop the step too, so the stop itself is read off the record.
	cancels := 0
	for _, e := range r.record() {
		if e.GetInput().GetInput().GetCancel() != nil {
			cancels++
		}
	}
	assert.Equal(t, 1, cancels)
}

func TestAdapter_TalksInOneConversationAndTakesNoOtherWork(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	_, end := r.done("s", "one")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	r.idle("s")

	r.give("s", "two", "another-conversation-1", "say what was said")
	_, other := r.done("s", "two")
	r.give("s", "three", "", "say work")
	_, work := r.done("s", "three")

	assert.Equal(t, v1alpha1.OutcomeFailed, other.Outcome)
	assert.Equal(t, "a bot on this engine talks in one conversation, and this is another one", other.Reason)
	assert.Equal(t, v1alpha1.OutcomeFailed, work.Outcome)
	assert.Equal(t, "a bot on this engine talks in one conversation, and takes no work that a task, a bot or a time started", work.Reason)
	assert.Len(t, r.heard(), 1)
	// The control: the conversation the body talks in goes on.
	r.give("s", "four", chat, "say again")
	_, again := r.done("s", "four")
	assert.Equal(t, v1alpha1.OutcomeCompleted, again.Outcome, again.Reason)
}

func TestAdapter_TakesNoTurnWhereTheConversationsNameIsLost(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	_, end := r.done("s", "one")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	r.idle("s")

	require.NoError(t, os.Remove(r.config.StateFile))
	r.give("s", "two", chat, "say hello again")
	_, lost := r.done("s", "two")

	assert.Equal(t, v1alpha1.OutcomeFailed, lost.Outcome)
	assert.Equal(t, "the body no longer knows which conversation it talks in, so it takes no turn", lost.Reason)
	assert.Len(t, r.heard(), 1)
}

func TestAdapter_ForgetsItsConversationAndThenTakesAnother(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	r.done("s", "one")
	r.idle("s")
	forget := func(conversation string) int {
		return r.call(http.MethodPost, "sessions/s/conversations/"+conversation+"/forget", nil, nil)
	}

	require.Equal(t, http.StatusNoContent, forget("never-held-conversation"))
	require.Len(t, r.heard(), 1)
	require.Equal(t, http.StatusNoContent, forget(chat))
	assert.Empty(t, r.heard())
	assert.Equal(t, http.StatusNoContent, forget(chat))
	// The turn of another conversation reaches the body. Adam's fake brain takes no input after a forget,
	// whose numbers go on, so the turn is stopped here.
	r.give("s", "two", "conversation-chat-2", "say again")

	require.Eventually(t, func() bool { return len(r.heard()) == 1 }, 20*time.Second, 50*time.Millisecond)
	assert.Contains(t, r.heard()[0], "say again")
	require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks/two/stop", nil, nil))
}

func TestAdapter_FailsAForgetWhileAUnitKeepsSomethingAndAsksAgainUnderTheSameKey(t *testing.T) {
	r := newRig(t)
	r.session("s")
	r.give("s", "one", chat, "say hello")
	r.done("s", "one")
	r.idle("s")
	body, ok := r.config.Body.(*watched)
	require.True(t, ok)
	forget := func() int {
		return r.call(http.MethodPost, "sessions/s/conversations/"+chat+"/forget", nil, nil)
	}

	body.keep("computer")
	assert.Equal(t, http.StatusInternalServerError, forget())
	r.give("s", "two", "conversation-chat-2", "say again")
	_, end := r.done("s", "two")
	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome, "another conversation before the first is gone")
	r.idle("s")
	body.keep()
	assert.Equal(t, http.StatusNoContent, forget())

	keys := body.forgotten()
	require.Len(t, keys, 2)
	assert.Equal(t, keys[0], keys[1])
}

func TestAdapter_TakesNoModelAndNoVariablesForOneTask(t *testing.T) {
	r := newRig(t)
	r.session("s")

	for id, task := range map[string]v1alpha1.TaskRequest{
		"model":     {Model: "another-model"},
		"variables": {Environment: map[string]string{"GRANTED": "value"}},
	} {
		task.ID, task.Conversation, task.Input = id, chat, []v1alpha1.Input{{Text: "say hello", Origin: v1alpha1.OriginPerson}}
		require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks", task, nil))
		_, end := r.done("s", id)
		assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome, id)
		assert.NotContains(t, end.Reason, "value", id)
		r.idle("s")
	}
	assert.Empty(t, r.heard())
}
