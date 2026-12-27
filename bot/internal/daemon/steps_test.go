package daemon_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	host "github.com/garamsh/garam/bot/internal/bot"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// workingOn gives reviewer the message m-1 and begins its task t-1.
func workingOn(t *testing.T, f *fixture) daemon.Service {
	t.Helper()
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	_, err := svc.GiveMessage("reviewer", "m-1", v1alpha1.NewMessage{Content: "review"})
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
	_, err := svc.GiveMessage("reviewer", "m-2", v1alpha1.NewMessage{Content: "then this"})
	require.NoError(t, err)

	_, err = svc.StopMessage("reviewer", "m-1")
	require.NoError(t, err)

	for name, at := range map[string]daemon.Service{"at once": svc, "after a restart": f.start(t)} {
		assignment, _ := at.Assignment()
		require.Len(t, assignment.Bots, 1, name)
		assert.Equal(t, []string{"m-1"}, assignment.Bots[0].StopMessages, name)
	}
}

// stepsFile is where the state directory keeps the steps of reviewer's m-1.
func stepsFile(f *fixture) string {
	return filepath.Join(daemon.MessagesDir(f.opts.StateDir), "reviewer", "m-1.steps")
}

func messageNow(t *testing.T, svc daemon.Service) v1alpha1.Message {
	t.Helper()
	m, err := svc.Message("reviewer", "m-1")
	require.NoError(t, err)
	return m
}

func TestStopMessage_AStoppedMessageBeginsNoTaskAfterARestart(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	_, err := svc.MessageEnvironment("reviewer", "m-1")
	require.NoError(t, err)
	_, err = svc.StopMessage("reviewer", "m-1")
	require.NoError(t, err)

	svc = f.start(t)
	_, err = svc.MessageEnvironment("reviewer", "m-1")

	require.ErrorIs(t, err, daemon.ErrMessageDone)
	assert.Equal(t, v1alpha1.OutcomeCancelled, messageNow(t, svc).Outcome)
}

func TestStopMessage_EndsAtOnceABegunMessageOfAStoppedBot(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	_, err := svc.MessageEnvironment("reviewer", "m-1")
	require.NoError(t, err)
	reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepRunning, ""))
	_, err = svc.SetStopped("reviewer", true)
	require.NoError(t, err)

	stopped, err := svc.StopMessage("reviewer", "m-1")

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OutcomeCancelled, stopped.Outcome)
	assert.Equal(t, v1alpha1.StepCancelled, readSteps(t, svc).Steps[0].State)
}

func TestStopMessage_EndsAMessageThatWaits(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	_, err := svc.GiveMessage("reviewer", "m-1", v1alpha1.NewMessage{Content: "review"})
	require.NoError(t, err)

	stopped, err := svc.StopMessage("reviewer", "m-1")

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.MessageDone, stopped.State)
	assert.Equal(t, v1alpha1.OutcomeCancelled, stopped.Outcome)
	_, err = svc.MessageEnvironment("reviewer", "m-1")
	assert.ErrorIs(t, err, daemon.ErrMessageDone)
}

func TestSteps_TheHostsEndCancelsTheStepItLeftRunning(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepRunning, ""))

	svc.SetHost(v1alpha1.HostFailed, "", "gone")

	assert.Equal(t, v1alpha1.StepCancelled, readSteps(t, svc).Steps[0].State)
}

// unwritable keeps the Bot's records from being written until the func it answers is called.
func unwritable(t *testing.T, f *fixture) func() {
	t.Helper()
	dir := filepath.Dir(stepsFile(f))
	require.NoError(t, os.Chmod(dir, 0o500))
	restore := func() { require.NoError(t, os.Chmod(dir, 0o700)) }
	t.Cleanup(restore)
	return restore
}

func TestSteps_AReportSentAgainAfterAFailedWriteIsKept(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	done := hosting.StepsReport{Steps: []v1alpha1.StepContent{step("s-1", v1alpha1.StepDone, "output")}}
	restore := unwritable(t, f)
	_, err := svc.ReportSteps("child-1", "reviewer", "t-1", done)
	require.ErrorIs(t, err, daemon.ErrNotKept)
	_, err = svc.ReportSteps("child-1", "reviewer", "t-1", done)
	require.ErrorIs(t, err, daemon.ErrNotKept, "a report that changes nothing owes the write still")
	restore()

	_, err = svc.ReportSteps("child-1", "reviewer", "t-1", done)

	require.NoError(t, err)
	got := readSteps(t, f.start(t)).Steps
	require.Len(t, got, 1)
	assert.Equal(t, "output", got[0].Output)
}

func TestSteps_AReadWritesWhatAFailedWriteOwes(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	restore := unwritable(t, f)
	_, err := svc.ReportSteps("child-1", "reviewer", "t-1",
		hosting.StepsReport{Steps: []v1alpha1.StepContent{step("s-1", v1alpha1.StepDone, "output")}})
	require.ErrorIs(t, err, daemon.ErrNotKept)
	require.Len(t, readSteps(t, svc).Steps, 1, "the read answers what is held")
	restore()

	readSteps(t, svc)

	assert.Len(t, readSteps(t, f.start(t)).Steps, 1)
}

// sweeping runs the place's clock-driven work until the test ends.
func sweeping(t *testing.T, svc daemon.Service) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
}

func keptSteps(t *testing.T, f *fixture) string {
	t.Helper()
	data, err := os.ReadFile(stepsFile(f))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	require.NoError(t, err)
	return string(data)
}

func TestSteps_AnOutputPastItsTimeLeavesTheDiskWithoutARead(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepDone, "secret words"))
	require.Contains(t, keptSteps(t, f), "secret words")

	f.clock.Add(v1alpha1.StepOutputKept)
	sweeping(t, f.start(t))

	require.Eventually(t, func() bool { return !strings.Contains(keptSteps(t, f), "secret words") },
		10*time.Second, 50*time.Millisecond)
}

func TestSteps_GoFromTheDiskWithTheirMessage(t *testing.T) {
	for name, gone := range map[string]func(svc daemon.Service) error{
		"taken": func(svc daemon.Service) error { return svc.TakeMessage("reviewer", "m-1") },
		"forgotten": func(svc daemon.Service) error {
			_, err := svc.EndForgottenMessages("reviewer", []string{"m-1"})
			if err != nil {
				return err
			}
			return svc.TakeMessage("reviewer", "m-1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			svc := workingOn(t, f)
			reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepDone, "output"))
			_, err := svc.StopMessage("reviewer", "m-1")
			require.NoError(t, err)
			svc.SetHost(v1alpha1.HostFailed, "", "gone")
			_, err = svc.MessageEnvironment("reviewer", "m-1")
			require.ErrorIs(t, err, daemon.ErrMessageDone)
			require.FileExists(t, stepsFile(f))

			require.NoError(t, gone(svc))

			assert.NoFileExists(t, stepsFile(f))
		})
	}
}

func TestSteps_OfATaskNotInHandAreDropped(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)

	reportSteps(t, svc, "t-9", step("s-9", v1alpha1.StepDone, "output"))

	assert.Empty(t, readSteps(t, svc).Steps)
}

func TestSteps_RunningStepsLoseTheirOutputPastWhatAMessageKeeps(t *testing.T) {
	svc := workingOn(t, newFixture(t))
	full := strings.Repeat("a", v1alpha1.MaxStepOutput)
	for i := range v1alpha1.MaxStepsOutput/v1alpha1.MaxStepOutput + 1 {
		reportSteps(t, svc, "t-1", step(fmt.Sprintf("s-%d", i), v1alpha1.StepRunning, full))
	}

	got := readSteps(t, svc).Steps

	assert.Empty(t, got[0].Output)
	assert.Equal(t, full, got[1].Output)
}

// restarted is the place as a start of the daemon leaves it, with a host running: it knows of no task.
func restarted(t *testing.T, f *fixture) daemon.Service {
	t.Helper()
	svc := f.start(t)
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	return svc
}

func TestSteps_NoneIsLeftRunningOfAMessageWhoseTaskIsEnded(t *testing.T) {
	stop := func(svc daemon.Service) {
		_, err := svc.SetStopped("reviewer", true)
		require.NoError(t, err)
	}
	fail := func(svc daemon.Service) { svc.SetHost(v1alpha1.HostFailed, "", "gone") }
	for name, c := range map[string]struct {
		restart bool
		end     func(daemon.Service)
	}{
		"the Bot is stopped now":                           {end: stop},
		"the host fails after a restart of the daemon":     {restart: true, end: fail},
		"the Bot is stopped after a restart of the daemon": {restart: true, end: stop},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			svc := workingOn(t, f)
			reportSteps(t, svc, "t-1", step("s-1", v1alpha1.StepRunning, ""))
			if c.restart {
				svc = restarted(t, f)
				require.Equal(t, v1alpha1.StepRunning, readSteps(t, svc).Steps[0].State)
			}

			c.end(svc)

			assert.Equal(t, v1alpha1.StepCancelled, readSteps(t, svc).Steps[0].State)
		})
	}
}

func TestSteps_ATaskBegunAgainAfterARestartCancelsWhatItsEarlierRunLeftRunning(t *testing.T) {
	f := newFixture(t)
	reportSteps(t, workingOn(t, f), "t-1", step("s-1", v1alpha1.StepRunning, ""))
	svc := restarted(t, f)

	beginTask(t, svc, "t-1", "m-1")

	assert.Equal(t, v1alpha1.StepCancelled, readSteps(t, svc).Steps[0].State)
}

func TestSteps_TheStopOfABegunMessageIsKeptWithItsStepsCancelled(t *testing.T) {
	f := newFixture(t)
	reportSteps(t, workingOn(t, f), "t-1", step("s-1", v1alpha1.StepRunning, ""))
	svc := restarted(t, f)
	_, err := svc.StopMessage("reviewer", "m-1")
	require.NoError(t, err)
	require.Contains(t, keptSteps(t, f), `"state":"running"`)

	_, err = svc.MessageEnvironment("reviewer", "m-1")

	require.ErrorIs(t, err, daemon.ErrMessageDone)
	assert.Contains(t, keptSteps(t, f), `"state":"cancelled"`, "no read has to end it")
}

func TestStopMessage_AnEndThatIsNotKeptLeavesTheMessage(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	_, err := svc.GiveMessage("reviewer", "m-1", v1alpha1.NewMessage{Content: "review"})
	require.NoError(t, err)
	restore := unwritable(t, f)

	_, err = svc.StopMessage("reviewer", "m-1")

	require.ErrorIs(t, err, daemon.ErrNotKept)
	restore()
	assert.True(t, host.InboxHolds(filepath.Join(daemon.InboxDir(f.opts.StateDir), "reviewer"), "m-1"),
		"a message with no end is still there to run")
}

func TestSteps_ASweepWritesWhatAFirstWriteFailedToKeep(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	restore := unwritable(t, f)
	_, err := svc.ReportSteps("child-1", "reviewer", "t-1",
		hosting.StepsReport{Steps: []v1alpha1.StepContent{step("s-1", v1alpha1.StepDone, "output")}})
	require.ErrorIs(t, err, daemon.ErrNotKept)
	restore()
	require.Empty(t, keptSteps(t, f))

	sweeping(t, svc)

	require.Eventually(t, func() bool { return strings.Contains(keptSteps(t, f), "output") },
		10*time.Second, 50*time.Millisecond)
}

func TestSteps_ABidirectionalControlOfAnOutputIsKeptAsAMark(t *testing.T) {
	svc := workingOn(t, newFixture(t))
	s := step("s-1", v1alpha1.StepDone, "a\u202eb\u061cc")
	s.Command = "ls \u2066x"

	reportSteps(t, svc, "t-1", s)

	got := readSteps(t, svc).Steps[0]
	assert.Equal(t, "a\ufffdb\u00b7c", got.Output)
	assert.Equal(t, "ls \ufffdx", got.Command)
}
