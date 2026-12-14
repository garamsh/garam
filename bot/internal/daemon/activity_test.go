package daemon_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

func TestAStopAfterTheCurrentTaskThatTheDaemonDidNotOutliveIsComplete(t *testing.T) {
	f := newFixture(t)
	first := f.start(t)
	putBot(t, first, "reviewer", "", "Reviews")
	first.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, first.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review"}))
	pending, err := first.StopAfterCurrent("reviewer")
	require.NoError(t, err)
	// Control: the stop is pending, not complete, while the task is in hand.
	require.True(t, pending.Stopping)
	require.False(t, pending.Stopped)

	got := getBot(t, f.start(t), "reviewer")

	assert.True(t, got.Stopped)
	assert.False(t, got.Stopping)
}

func TestAFinishedTaskPastItsTimeIsNotAnsweredBeforeTheNextTick(t *testing.T) {
	f := newFixture(t)
	// Run, which ticks, is never started, so only the read itself can leave the task out.
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review", Outcome: "done"}))
	// Control: it is answered within its time.
	f.clock.Add(v1alpha1.FinishedKept - time.Hour)
	held, err := svc.Activity("reviewer")
	require.NoError(t, err)
	require.Len(t, held.Finished, 1)

	f.clock.Add(2 * time.Hour)

	got, err := svc.Activity("reviewer")
	require.NoError(t, err)
	assert.Empty(t, got.Finished)
	assert.Empty(t, getBot(t, svc, "reviewer").Activity.Finished)
}

func TestItems_ASubagentRunsInTheTaskInHandAndIsDoneAfter(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review"}))
	started := f.clock.Now().UTC().Truncate(time.Second)

	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-1", hosting.Item{Summary: "Subagent Explore"}))
	f.clock.Add(time.Minute)
	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-1",
		hosting.Item{Summary: "Subagent Explore", Steps: []string{"Grep", "Read"}}))

	running := getBot(t, svc, "reviewer").Activity.Items
	require.Len(t, running, 1)
	assert.Equal(t, v1alpha1.WorkItem{ID: "i-1", Summary: "Subagent Explore", State: v1alpha1.ItemRunning,
		StartedAt: started, Steps: []string{"Grep", "Read"}}, running[0])

	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-1",
		hosting.Item{Summary: "Subagent Explore", Outcome: v1alpha1.OutcomeDone, Steps: []string{"Grep", "Read"}}))

	got, err := svc.Activity("reviewer")
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, v1alpha1.OutcomeDone, got.Items[0].State)
	require.NotNil(t, got.Items[0].EndedAt)
	assert.Equal(t, started.Add(time.Minute), *got.Items[0].EndedAt)
	// Control: the task is still in hand; its item ended alone.
	assert.NotNil(t, got.Current)
}

func TestItems_ARunningItemIsCancelledWhenItsTaskEndsAndLaterReportsChangeNothing(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review"}))
	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-1", hosting.Item{Summary: "Subagent"}))
	require.NoError(t, svc.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review", Outcome: v1alpha1.OutcomeDone}))

	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-1", hosting.Item{Summary: "Subagent", Outcome: v1alpha1.OutcomeDone}))
	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-2", hosting.Item{Summary: "Late"}))

	got, err := svc.Activity("reviewer")
	require.NoError(t, err)
	require.Len(t, got.Items, 1, "an item of a task not in hand is not taken")
	assert.Equal(t, v1alpha1.OutcomeCancelled, got.Items[0].State)
}

func TestItems_ARunningItemIsCancelledWhenTheHostChildEnds(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review"}))
	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "i-1", hosting.Item{Summary: "Subagent"}))

	svc.SetHost(v1alpha1.HostStopped, "", "")

	got, err := svc.Activity("reviewer")
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	assert.Equal(t, v1alpha1.OutcomeCancelled, got.Items[0].State)
}

func TestItems_AnEndedItemIsKept24HoursAndAtMost200(t *testing.T) {
	f := newFixture(t)
	svc := f.start(t)
	putBot(t, svc, "reviewer", "", "Reviews")
	svc.SetHost(v1alpha1.HostRunning, "child-1", "")
	require.NoError(t, svc.ReportTask("child-1", "reviewer", "t-1", hosting.Task{Summary: "Review"}))
	require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", "running", hosting.Item{Summary: "Subagent"}))
	for i := range v1alpha1.MaxItems {
		require.NoError(t, svc.ReportItem("child-1", "reviewer", "t-1", fmt.Sprintf("i-%d", i),
			hosting.Item{Summary: "Subagent", Outcome: v1alpha1.OutcomeDone}))
	}

	got, err := svc.Activity("reviewer")
	require.NoError(t, err)
	require.Len(t, got.Items, v1alpha1.MaxItems)
	assert.Equal(t, "running", got.Items[len(got.Items)-1].ID, "the oldest ended item is dropped first")

	f.clock.Add(v1alpha1.FinishedKept + time.Second)
	got, err = svc.Activity("reviewer")
	require.NoError(t, err)
	require.Len(t, got.Items, 1, "an ended item past its time is not answered")
	assert.Equal(t, v1alpha1.ItemRunning, got.Items[0].State)
}
