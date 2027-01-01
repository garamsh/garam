package bodyadapter_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	bodyv1 "github.com/garamsh/adam/pkg/sdk/contract/adam/body/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/bodyadapter"
)

func gone(unit *bodyv1.UnitState) { unit.Registered, unit.Devices = false, nil }

func away(unit *bodyv1.UnitState) {
	for _, device := range unit.GetDevices() {
		device.Reachable = false
	}
}

func connectWithin(within time.Duration) func(*bodyadapter.Config) {
	return func(c *bodyadapter.Config) { c.ConnectWithin = within }
}

func (r *rig) watched() *watched {
	r.t.Helper()
	body, ok := r.config.Body.(*watched)
	require.True(r.t, ok)

	return body
}

func TestAdapter_TellsTheBodyNothingUntilTheComputerHasJoined(t *testing.T) {
	for name, change := range map[string]func(*bodyv1.UnitState){"not registered": gone, "away": away} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.watched().hide(bodyadapter.ComputerPlugin, change)
			r.session("s")

			r.give("s", "one", chat, "run echo hello")

			assert.Never(t, func() bool { return len(r.watched().told()) > 0 }, time.Second, 50*time.Millisecond)
			r.watched().hide(bodyadapter.ComputerPlugin, nil)
			events, end := r.done("s", "one")
			assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
			assert.Contains(t, messages(events), "exit 0: hello")
		})
	}
}

func TestAdapter_FailsTheTurnWhoseComputerDoesNotJoin(t *testing.T) {
	r := newRig(t, connectWithin(time.Second))
	r.watched().hide(bodyadapter.ComputerPlugin, gone)
	r.session("s")

	r.give("s", "one", chat, "run echo hello")
	_, end := r.done("s", "one")

	assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
	assert.Equal(t, "the body's connection to the computer was not there within 1s, so the turn was not given to the model", end.Reason)
	assert.Empty(t, r.watched().told())
	// The computer is back, and the same task is given as one the body never heard.
	r.watched().hide(bodyadapter.ComputerPlugin, nil)
	r.idle("s")
	r.give("s", "two", chat, "run echo again")
	_, end = r.done("s", "two")
	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
}

func TestAdapter_GivesATurnWithoutTheToolServerThatDoesNotJoin(t *testing.T) {
	// A second connection, the computer's program under a tool server's name, whose unit is hidden.
	r := newRig(t, connectWithin(time.Second), func(c *bodyadapter.Config) {
		c.Spec = proto.CloneOf(c.Spec)
		tools := proto.CloneOf(c.Spec.Plugins[1])
		tools.Name = "tools-0"
		c.Spec.Plugins = append(c.Spec.Plugins, tools)
		c.Spec.Routes = append(c.Spec.Routes, &bodyv1.Route{Connection: "tools-0", Brain: "mind"})
	})
	r.watched().hide("tools-0", gone)
	r.session("s")

	r.give("s", "one", chat, "run echo hello")
	events, end := r.done("s", "one")

	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	gone := "The bot goes without the tool server tools-0, which was not there within 1s, until it is back."
	assert.Contains(t, messages(events), gone)

	// The next turn neither waits for it nor says so again.
	r.idle("s")
	asked := time.Now()
	r.give("s", "two", chat, "run echo again")
	events, end = r.done("s", "two")
	assert.Less(t, time.Since(asked), time.Second)
	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.NotContains(t, messages(events), gone)

	// Once it is back, that is said once.
	r.watched().hide("tools-0", nil)
	back := "The tool server tools-0 is back."
	r.idle("s")
	r.give("s", "three", chat, "run echo three")
	events, _ = r.done("s", "three")
	assert.Contains(t, messages(events), back)
	r.idle("s")
	r.give("s", "four", chat, "run echo four")
	events, _ = r.done("s", "four")
	assert.NotContains(t, messages(events), back)
	assert.Len(t, r.watched().told(), 4)
}

func TestAdapter_StopsAtOnceATurnThatWaitsForTheComputer(t *testing.T) {
	r := newRig(t)
	r.watched().hide(bodyadapter.ComputerPlugin, gone)
	r.session("s")
	r.give("s", "one", chat, "run echo hello")

	require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks/one/stop", nil, nil))
	_, end := r.done("s", "one")

	assert.Equal(t, v1alpha1.OutcomeStopped, end.Outcome, end.Reason)
	assert.Empty(t, r.watched().told())
}

func TestAdapter_FailsTheTurnWhileTheOneBeforeCannotBeEndedBehind(t *testing.T) {
	r := newRig(t, func(c *bodyadapter.Config) { c.LeftWithin = time.Second })
	r.computer.fail(errors.New("502"))
	r.session("s")
	r.give("s", "one", chat, "run echo hello")
	_, end := r.done("s", "one")
	require.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)

	for _, task := range []string{"two", "three"} {
		r.give("s", task, chat, "run echo "+task)
		_, end = r.done("s", task)
		assert.Equal(t, v1alpha1.OutcomeFailed, end.Outcome)
		assert.Equal(t, "the clean-up of the turn before did not get through at the computer within 1s, "+
			"so the turn was not given to the model", end.Reason)
	}
	assert.Len(t, r.watched().told(), 1)

	r.computer.fail(nil)
	r.idle("s")
	r.give("s", "four", chat, "run echo four")
	events, end := r.done("s", "four")
	assert.Equal(t, v1alpha1.OutcomeCompleted, end.Outcome, end.Reason)
	assert.Contains(t, messages(events), "exit 0: four")
}

func TestAdapter_StopsAtOnceATurnThatWaitsForTheOneBefore(t *testing.T) {
	r := newRig(t)
	r.computer.fail(errors.New("502"))
	r.session("s")
	r.give("s", "one", chat, "run echo hello")
	r.done("s", "one")
	r.give("s", "two", chat, "run echo again")

	require.Equal(t, http.StatusAccepted, r.call(http.MethodPost, "sessions/s/tasks/two/stop", nil, nil))
	_, end := r.done("s", "two")

	assert.Equal(t, v1alpha1.OutcomeStopped, end.Outcome, end.Reason)
	assert.Len(t, r.watched().told(), 1)
	// The test's end is not to leave the clean-up going on.
	r.computer.fail(nil)
	r.idle("s")
}
