package daemon_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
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

func TestSetNoRoom_EndsAtOnceABegunMessageThatItsOwnerStops(t *testing.T) {
	f := newFixture(t)
	svc := workingOn(t, f)
	_, err := svc.MessageEnvironment("reviewer", "m-1")
	require.NoError(t, err)
	svc.SetNoRoom(true)

	stopped, err := svc.StopMessage("reviewer", "m-1")

	require.NoError(t, err)
	assert.Equal(t, v1alpha1.OutcomeCancelled, stopped.Outcome)
}

func TestSetNoRoom_LeavesTheMessageInHandAsAStopByItsOwnerDoes(t *testing.T) {
	left := func(hold, release func(daemon.Service)) (held, after v1alpha1.Message) {
		svc := workingOn(t, newFixture(t))
		_, err := svc.MessageEnvironment("reviewer", "m-1")
		require.NoError(t, err)
		hold(svc)
		held = messageNow(t, svc)
		release(svc)
		_, err = svc.MessageEnvironment("reviewer", "m-1")
		require.NoError(t, err, "the Bot takes it again")
		return held, messageNow(t, svc)
	}
	stop := func(stopped bool) func(daemon.Service) {
		return func(svc daemon.Service) {
			_, err := svc.SetStopped("reviewer", stopped)
			require.NoError(t, err)
		}
	}
	room := func(held bool) func(daemon.Service) {
		return func(svc daemon.Service) { svc.SetNoRoom(held) }
	}

	ownerHeld, ownerAfter := left(stop(true), stop(false))
	roomHeld, roomAfter := left(room(true), room(false))

	for _, pair := range [][2]v1alpha1.Message{{ownerHeld, roomHeld}, {ownerAfter, roomAfter}} {
		assert.Equal(t, pair[0].State, pair[1].State)
		assert.Equal(t, pair[0].Outcome, pair[1].Outcome)
	}
	assert.Empty(t, roomAfter.Outcome)
}
