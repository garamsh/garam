package message_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/garam-desktop/internal/message"
)

// running gives mira body and begins it, as mira's host does.
func (h *hub) running(t *testing.T, body string) message.Message {
	t.Helper()
	m := h.send(t, body)
	h.deliver(t)
	require.NoError(t, h.api.StartMessageTask("mira", body, m.ID))
	return m
}

func (h *hub) report(t *testing.T, id, state, output string) {
	t.Helper()
	require.NoError(t, h.api.ReportStep("mira", v1alpha1.StepContent{
		ID: id, Name: "Bash", Command: "ls", State: state, Output: output,
	}))
}

func (h *hub) finish(t *testing.T, id, outcome string) []message.Message {
	t.Helper()
	require.NoError(t, h.api.FinishMessage("mira", id, outcome, ""))
	return h.deliver(t)
}

// work is the work of the message id in mira's chat.
func (h *hub) work(t *testing.T, id string) message.Work {
	t.Helper()
	works, err := h.ChatWorks(t.Context(), "mira")
	require.NoError(t, err)
	for _, w := range works {
		if w.Message == id {
			return w
		}
	}
	require.FailNow(t, "no work of "+id)
	return message.Work{}
}

func (h *hub) steps(t *testing.T, id string) []message.Step {
	t.Helper()
	steps, err := h.WorkSteps(t.Context(), id)
	require.NoError(t, err)
	return steps
}

func TestWorkSteps_KeepsAWorkAndItsStepsOverARestart(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "list")
	require.NoError(t, h.NameWork(t.Context(), "mira", m.ID, "Listing", nil, nil))
	h.report(t, "one", v1alpha1.StepRunning, "")
	require.Len(t, h.steps(t, m.ID), 1)
	h.report(t, "one", v1alpha1.StepDone, "a.txt")
	h.report(t, "two", v1alpha1.StepDone, "b.txt")
	h.finish(t, m.ID, v1alpha1.OutcomeDone)

	h.close()
	h.start(t)

	work := h.work(t, m.ID)
	assert.Equal(t, "Listing", work.Name)
	assert.Equal(t, message.WorkDone, work.State)
	assert.Equal(t, 2, work.Steps)
	assert.NotNil(t, work.EndedAt)
	assert.NotNil(t, work.NewsAt)
	steps := h.steps(t, m.ID)
	require.Len(t, steps, 2)
	assert.Equal(t, []string{"done", "a.txt"}, []string{steps[0].State, steps[0].Output})
	assert.Equal(t, "b.txt", steps[1].Output)
}

func TestWorkSteps_ReadsNoStepsOfAWorkNobodyOpenedUntilItEnds(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "list")
	h.report(t, "one", v1alpha1.StepDone, "a.txt")
	h.deliver(t)

	held, err := h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	assert.Empty(t, held)

	h.finish(t, m.ID, v1alpha1.OutcomeDone)

	held, err = h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	assert.Len(t, held, 1)
}

func TestNameWork_RefusesATaskTheBotDoesNotHaveInHand(t *testing.T) {
	h := newHub(t)
	h.running(t, "one")
	m := h.send(t, "two")

	err := h.NameWork(t.Context(), "mira", m.ID, "Listing", nil, nil)

	require.ErrorIs(t, err, message.ErrNoTask)
	assert.Empty(t, h.work(t, m.ID).Name)
}

func TestStopWork_EndsAWaitingWorkWhichIsNeverGiven(t *testing.T) {
	h := newHub(t)
	first := h.running(t, "one")
	second := h.send(t, "two")

	require.NoError(t, h.StopWork(t.Context(), second.ID))
	require.NoError(t, h.api.FinishMessage("mira", first.ID, v1alpha1.OutcomeDone, "did one"))
	replies := h.deliver(t)
	h.deliver(t)

	assert.Equal(t, message.WorkStopped, h.work(t, second.ID).State)
	assert.NotNil(t, h.work(t, second.ID).EndedAt)
	_, given := h.inputs.Load(second.ID)
	assert.False(t, given, "a stopped work is not given")
	assert.Len(t, replies, 1, "the first work's answer alone")
}

func TestStopWork_KeepsAStoppedWorkWithNoWordInTheBotsName(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")

	require.NoError(t, h.StopWork(t.Context(), m.ID))
	replies := h.finish(t, m.ID, v1alpha1.OutcomeCancelled)

	assert.Empty(t, replies)
	assert.Equal(t, message.WorkStopped, h.work(t, m.ID).State)
	assert.Equal(t, [][3]string{{"owner", "one", "done"}}, h.said(t))
}

func TestStopWork_TellsWhichWorkWasStopped(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")

	require.NoError(t, h.StopWork(t.Context(), m.ID))

	assert.Equal(t, []string{m.ID}, h.stopped)
}

func TestStopWork_LeavesAWorkThatFinishedFirstAsDone(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")

	require.NoError(t, h.StopWork(t.Context(), m.ID))
	h.finish(t, m.ID, v1alpha1.OutcomeDone)

	assert.Equal(t, message.WorkDone, h.work(t, m.ID).State)
}

func TestStopWork_RefusesAWorkThatEnded(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	h.finish(t, m.ID, v1alpha1.OutcomeDone)

	assert.ErrorIs(t, h.StopWork(t.Context(), m.ID), message.ErrEnded)
}

func TestDeliver_KeepsTheAnswerWhereTheDaemonRefusesTheSteps(t *testing.T) {
	// The hub is admitted to the daemon and is not its place owner.
	h := newHubOf(t, os.Getuid()+1)
	m := h.running(t, "list")
	h.report(t, "one", v1alpha1.StepDone, "a.txt")
	assert.Empty(t, h.steps(t, m.ID))
	require.NoError(t, h.api.FinishMessage("mira", m.ID, v1alpha1.OutcomeDone, "listed"))

	replies := h.deliver(t)

	require.Len(t, replies, 1)
	assert.Equal(t, "listed", replies[0].Body)
	assert.Equal(t, message.WorkDone, h.work(t, m.ID).State)
}

func TestStopWork_SendsAStopOnceTheDaemonCanBeAskedToAWorkItHolds(t *testing.T) {
	h := newHub(t)
	// The daemon takes the message and its answer is lost.
	h.lost = 1
	m := h.send(t, "one")
	h.deliver(t)
	require.NoError(t, h.api.StartMessageTask("mira", "one", m.ID))
	h.cut = true

	require.NoError(t, h.StopWork(t.Context(), m.ID))
	h.deliver(t)
	assert.Equal(t, message.WorkStopping, h.work(t, m.ID).State)

	h.cut = false
	h.deliver(t)
	assert.Equal(t, message.WorkStopping, h.work(t, m.ID).State, "it has not ended")
	h.finish(t, m.ID, v1alpha1.OutcomeCancelled)
	assert.Equal(t, message.WorkStopped, h.work(t, m.ID).State)
}

func TestStopWork_NeverGivesAWorkStoppedWhileTheDaemonCouldNotBeAsked(t *testing.T) {
	h := newHub(t)
	m := h.send(t, "one")
	h.cut = true

	require.NoError(t, h.StopWork(t.Context(), m.ID))
	h.deliver(t)
	assert.Equal(t, message.WorkStopping, h.work(t, m.ID).State)
	h.cut = false
	h.deliver(t)

	assert.Equal(t, message.WorkStopped, h.work(t, m.ID).State)
	_, given := h.inputs.Load(m.ID)
	assert.False(t, given)
}

func TestStopWork_KeepsAsStoppedAWorkWhoseStopWasAnsweredToNobody(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	h.lostStops = 1

	require.NoError(t, h.StopWork(t.Context(), m.ID))
	h.finish(t, m.ID, v1alpha1.OutcomeCancelled)

	assert.Equal(t, message.WorkStopped, h.work(t, m.ID).State)
}

func TestFinish_ClosesTheStepsStillRunningSoTheirOutputGoesInItsTime(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	started := time.Now().UTC().Truncate(time.Millisecond)
	ended := started.Add(time.Second)
	running := message.Step{ID: "run", State: "running", Output: "secret words", StartedAt: started}
	require.NoError(t, h.kept.KeepSteps(t.Context(), m.ID,
		message.StepChanges{Revision: 1, Total: 1, Steps: []message.Step{running}}))

	require.NoError(t, h.kept.Ended(t.Context(), m.ID, ended))
	_, err := h.kept.Finish(t.Context(), m.ID, message.TaskFailed, "", nil)
	require.NoError(t, err)
	closed, err := h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	require.Len(t, closed, 1)
	assert.Equal(t, "cancelled", closed[0].State, "the end closes it")
	// A read that began before the end brings a step it saw running.
	running.ID = "late"
	require.NoError(t, h.kept.KeepSteps(t.Context(), m.ID,
		message.StepChanges{Revision: 2, Total: 2, Steps: []message.Step{running}}))

	held, err := h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	require.Len(t, held, 2)
	for _, step := range held {
		assert.Equal(t, "cancelled", step.State, step.ID)
		require.NotNil(t, step.EndedAt, step.ID)
		assert.True(t, step.EndedAt.Equal(ended), "%s ended at %s", step.ID, step.EndedAt)
	}
	require.NoError(t, h.kept.DropOutputs(t.Context(), ended.Add(time.Millisecond)))
	held, err = h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	for _, step := range held {
		assert.Empty(t, step.Output, step.ID)
	}
}

func TestDeliver_DropsAnOutputAWeekAfterItsStepEndedAndKeepsItsSize(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	now := time.Now().UTC()
	old, recent := now.Add(-8*24*time.Hour), now.Add(-6*24*time.Hour)
	require.NoError(t, h.kept.KeepSteps(t.Context(), m.ID, message.StepChanges{Revision: 1, Total: 2, Steps: []message.Step{
		{ID: "old", State: "done", Output: "secret words", StartedAt: old, EndedAt: &old},
		{ID: "recent", State: "done", Output: "fresh words", StartedAt: recent, EndedAt: &recent},
	}}))

	h.deliver(t)

	held, err := h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	require.Len(t, held, 2)
	assert.Empty(t, held[0].Output)
	assert.Equal(t, &message.Cut{Bytes: len("secret words")}, held[0].OutputCut)
	assert.Equal(t, "fresh words", held[1].Output)
}

func TestWorkSteps_ShowsNoOutputPastItsTimeBeforeItIsDropped(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	old := time.Now().UTC().Add(-8 * 24 * time.Hour)
	require.NoError(t, h.kept.KeepSteps(t.Context(), m.ID, message.StepChanges{Revision: 1, Total: 1, Steps: []message.Step{
		{ID: "old", State: "done", Output: "secret words", StartedAt: old, EndedAt: &old},
	}}))
	h.report(t, "new", v1alpha1.StepRunning, "")

	steps := h.steps(t, m.ID)

	require.NotEmpty(t, steps)
	assert.Empty(t, steps[0].Output)
	assert.Equal(t, &message.Cut{Bytes: len("secret words")}, steps[0].OutputCut)
}

func TestWorkSteps_HoldsNoMoreThanAWorkKeeps(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	start := time.Now().UTC()
	output := strings.Repeat("x", message.MaxWorkOutput/100)
	changes := message.StepChanges{Revision: 1, Total: message.MaxWorkSteps + 1}
	for i := range message.MaxWorkSteps + 1 {
		at := start.Add(time.Duration(i) * time.Millisecond)
		changes.Steps = append(changes.Steps, message.Step{
			ID: "s" + at.Format("150405.000"), State: "done", Output: output, StartedAt: at, EndedAt: &at,
		})
	}

	require.NoError(t, h.kept.KeepSteps(t.Context(), m.ID, changes))

	held, err := h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	require.Len(t, held, message.MaxWorkSteps)
	assert.Equal(t, changes.Steps[1].ID, held[0].ID, "the oldest ended went")
	bytes := 0
	for _, step := range held {
		bytes += len(step.Output)
	}
	assert.LessOrEqual(t, bytes, message.MaxWorkOutput)
	assert.Equal(t, output, held[len(held)-1].Output, "the newest keep theirs")
}

func TestWorks_ListsAnEndedWorkForAnHour(t *testing.T) {
	h := newHub(t)
	old := h.send(t, "old")
	require.NoError(t, h.kept.Ended(t.Context(), old.ID, time.Now().Add(-61*time.Minute)))
	require.NoError(t, h.StopWork(t.Context(), old.ID))
	fresh := h.send(t, "fresh")
	require.NoError(t, h.StopWork(t.Context(), fresh.ID))
	waiting := h.send(t, "waiting")

	works, err := h.Works(t.Context())

	require.NoError(t, err)
	listed := []string{}
	for _, w := range works {
		listed = append(listed, w.Message)
	}
	assert.Equal(t, []string{fresh.ID, waiting.ID}, listed)
	assert.Equal(t, message.WorkStopped, h.work(t, old.ID).State, "the chat keeps it")
}

func TestDeleteChat_LeavesNoStepOfItsWorks(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")
	h.report(t, "one", v1alpha1.StepDone, "a.txt")
	h.finish(t, m.ID, v1alpha1.OutcomeDone)
	require.Len(t, h.steps(t, m.ID), 1)

	_, err := h.DeleteChat(t.Context(), "mira")

	require.NoError(t, err)
	held, err := h.kept.Steps(t.Context(), m.ID)
	require.NoError(t, err)
	assert.Empty(t, held)
	_, err = h.kept.Task(t.Context(), m.ID)
	assert.ErrorIs(t, err, message.ErrUnknown)
}

func TestStopWork_KeepsNoStopTheDaemonRefusesThisAccount(t *testing.T) {
	// The hub is admitted to the daemon and is not its place owner.
	h := newHubOf(t, os.Getuid()+1)
	first := h.running(t, "one")
	second := h.send(t, "two")

	require.ErrorIs(t, h.StopWork(t.Context(), second.ID), message.ErrStopRefused)
	assert.Equal(t, message.WorkWaiting, h.work(t, second.ID).State)

	h.finish(t, first.ID, v1alpha1.OutcomeDone)
	h.deliver(t)
	_, given := h.inputs.Load(second.ID)
	assert.True(t, given, "the messages behind go on")
}

func TestStopWork_WithdrawsAKeptStopTheDaemonThenRefuses(t *testing.T) {
	h := newHubOf(t, os.Getuid()+1)
	m := h.send(t, "one")
	h.cut = true
	require.NoError(t, h.StopWork(t.Context(), m.ID))
	h.cut = false

	_, err := h.Deliver(t.Context())
	require.ErrorIs(t, err, message.ErrStopRefused)
	h.deliver(t)

	assert.NotEqual(t, message.WorkStopping, h.work(t, m.ID).State)
	assert.Equal(t, "message.stop_refused", h.work(t, m.ID).StopFailure, "why is said")
	// Asked again, it is no longer of the stop that was refused.
	h.cut = true
	require.NoError(t, h.StopWork(t.Context(), m.ID))
	assert.Empty(t, h.work(t, m.ID).StopFailure)
	h.cut = false
	_, given := h.inputs.Load(m.ID)
	assert.True(t, given, "the message is given")
}
