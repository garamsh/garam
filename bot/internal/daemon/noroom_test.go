package daemon_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

func TestSetNoRoom_AssignsNoBotAndLeavesWhatItsOwnerStoppedStopped(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	putBot(t, svc, "tester", "", "Tests")
	_, err := svc.SetStopped("tester", true)
	require.NoError(t, err)
	_, changed := svc.Assignment()

	svc.SetNoRoom(true)

	select {
	case <-changed:
	default:
		t.Error("the host child is not told of the change")
	}
	assignment, _ := svc.Assignment()
	assert.Empty(t, assignment.Bots)
	held := getBot(t, svc, "reviewer")
	assert.False(t, held.Stopped, "its owner stopped it not")
	assert.Equal(t, v1alpha1.ReasonStopped, objectOf(t, held).Status.Conditions[0].Reason)
	activity, err := svc.Activity("reviewer")
	require.NoError(t, err)
	assert.Nil(t, activity.Current, "the task in hand is cancelled")
	require.Error(t, svc.ReportTask("child-1", "reviewer", "t-2", hosting.Task{Summary: "Of its own"}), "nothing it starts is taken")

	svc.SetNoRoom(false)

	assignment, _ = svc.Assignment()
	require.Len(t, assignment.Bots, 1)
	assert.False(t, getBot(t, svc, "reviewer").Stopped)
	assert.True(t, getBot(t, svc, "tester").Stopped)
}
