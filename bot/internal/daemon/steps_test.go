package daemon_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// workingOn gives reviewer the message m-1 and begins its task t-1.
func workingOn(t *testing.T, f *fixture) daemon.Service {
	t.Helper()
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	_, err := svc.GiveMessage("reviewer", "m-1", "review", nil, nil)
	require.NoError(t, err)
	beginTask(t, svc, "t-1", "m-1")
	return svc
}

func beginTask(t *testing.T, svc daemon.Service, task, message string) {
	t.Helper()
	require.NoError(t, svc.ReportTask("child-1", "reviewer", task, hosting.Task{Summary: "Review", Message: message}))
}

func reportSteps(t *testing.T, svc daemon.Service, task string, steps ...v1alpha1.StepContent) bool {
	t.Helper()
	watched, err := svc.ReportSteps("child-1", "reviewer", task, hosting.StepsReport{Steps: steps})
	require.NoError(t, err)
	return watched
}

func readSteps(t *testing.T, svc daemon.Service) v1alpha1.Steps {
	t.Helper()
	steps, err := svc.MessageSteps(context.Background(), "reviewer", "m-1", nil, 0)
	require.NoError(t, err)
	return steps
}

func step(id, state, output string) v1alpha1.StepContent {
	return v1alpha1.StepContent{ID: id, State: state, Output: output}
}

func TestSteps_ATaskIsWatchedForAWhileAfterARead(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	assert.False(t, reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepRunning, "")))

	readSteps(t, svc)
	f.clock.Add(v1alpha1.StepsWatched - time.Second)
	assert.True(t, reportSteps(t, svc, "t-1"))
	f.clock.Add(time.Second)
	assert.False(t, reportSteps(t, svc, "t-1"))
}

func TestSteps_ARestartKeepsAnEndedStepsOutputAndNotARunningOnes(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	reportSteps(t, svc, "t-1", step("ended", v1alpha1.StepDone, "kept"), step("running", v1alpha1.StepRunning, "live"))
	require.Equal(t, "live", readSteps(t, svc).Steps[1].Output)

	got := readSteps(t, f.start(t)).Steps

	require.Len(t, got, 2)
	assert.Equal(t, "kept", got[0].Output)
	assert.Empty(t, got[1].Output)
}

func TestSteps_AnOutputIsDroppedSevenDaysAfterItsStepEnded(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepDone, "output"))

	f.clock.Add(v1alpha1.StepOutputKept - time.Second)
	require.Equal(t, "output", readSteps(t, svc).Steps[0].Output)
	f.clock.Add(time.Second)
	got := readSteps(t, svc).Steps[0]

	assert.Empty(t, got.Output)
	require.NotNil(t, got.OutputCut)
	assert.Equal(t, len("output"), got.OutputCut.Bytes)
}

func TestSteps_AMessageKeepsItsNewestStepsAndCountsThemAll(t *testing.T) {
	svc := workingOn(t, newFixture(t))
	for i := range v1alpha1.MaxMessageSteps + 1 {
		reportSteps(t, svc, "t-1", step(fmt.Sprintf("s-%d", i), v1alpha1.StepDone, ""))
	}
	// A late report of a step that went counts it no second time.
	reportSteps(t, svc, "t-1", step("s-0", v1alpha1.StepDone, ""))

	got := readSteps(t, svc)

	assert.Len(t, got.Steps, v1alpha1.MaxMessageSteps)
	assert.Equal(t, v1alpha1.MaxMessageSteps+1, got.Total)
	assert.Equal(t, "s-1", got.Steps[0].ID)
}

func TestSteps_PastTheOutputAMessageKeepsTheOldestLoseTheirs(t *testing.T) {
	svc := workingOn(t, newFixture(t))
	full := strings.Repeat("a", v1alpha1.MaxStepOutput)
	for i := range v1alpha1.MaxStepsOutput/v1alpha1.MaxStepOutput + 1 {
		reportSteps(t, svc, "t-1", step(fmt.Sprintf("s-%d", i), v1alpha1.StepDone, full))
	}

	got := readSteps(t, svc).Steps

	assert.Empty(t, got[0].Output)
	assert.Equal(t, full, got[1].Output)
}

func TestSteps_ATaskThatTakesTheMessageAgainCancelsWhatTheEarlierOneLeftRunning(t *testing.T) {
	f := newFixture(t)
	reportSteps(t, workingOn(t, f), "t-1", step("s-1", v1alpha1.StepRunning, ""))
	// The restart loses the task in hand, so no task is seen to be replaced.
	svc := f.start(t)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")

	beginTask(t, svc, "t-2", "m-1")

	assert.Equal(t, v1alpha1.StepCancelled, readSteps(t, svc).Steps[0].State)
}

func TestStopMessage_NamesTheMessageInTheAssignmentAcrossARestartAndNoOther(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	_, err := svc.GiveMessage("reviewer", "m-2", "then this", nil, nil)
	require.NoError(t, err)

	_, err = svc.StopMessage("reviewer", "m-1")
	require.NoError(t, err)

	for name, at := range map[string]daemon.Service{"at once": svc, "after a restart": f.start(t)} {
		assignment, _ := at.Assignment()
		require.Len(t, assignment.Bots, 1, name)
		assert.Equal(t, []string{"m-1"}, assignment.Bots[0].StopMessages, name)
	}
}
