package message_test

import (
	"os"
	"testing"
	"time"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/participant"
)

// byItself are the ways a task starts with nobody having pressed
// anything.
var byItself = map[string]message.Draft{
	"an automation's due time": {Automation: "a-1"},
	"a request from outside":   {Automation: "a-1", Outside: "three commits"},
	"a meeting's start":        {ByItself: true},
}

// begin sends d to mira as the hub does in the owner's name.
func (h *hub) begin(t *testing.T, d message.Draft) (message.Message, error) {
	t.Helper()
	d.Kind, d.Sender, d.Recipient, d.Body = message.KindChat, participant.OwnerID, "mira", "report"
	return h.Send(t.Context(), d)
}

func (h *hub) flip(t *testing.T, on bool) {
	t.Helper()
	require.NoError(t, h.SetStopSwitch(t.Context(), on))
	held, err := h.StopSwitch(t.Context())
	require.NoError(t, err)
	require.Equal(t, on, held.On)
}

func TestStopSwitch_StartsNothingByItselfWhileItIsOn(t *testing.T) {
	for name, d := range byItself {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			h.flip(t, true)

			_, err := h.begin(t, d)
			require.ErrorIs(t, err, message.ErrStopped)
			works, err := h.Works(t.Context())
			require.NoError(t, err)
			assert.Empty(t, works, "nothing is kept of it")
			_, err = h.ask(t, "mira", "the owner's words")
			require.NoError(t, err, "control: what the owner says starts")

			h.flip(t, false)
			_, err = h.begin(t, d)
			require.NoError(t, err)
		})
	}
}

func TestStopSwitch_StopsWhatStartedByItselfAndLeavesTheOwnersOwn(t *testing.T) {
	for name, d := range byItself {
		t.Run(name, func(t *testing.T) {
			h := newHub(t)
			started, err := h.begin(t, d)
			require.NoError(t, err)
			h.deliver(t)
			require.NoError(t, h.api.StartMessageTask("mira", "report", started.ID))
			h.deliver(t)
			require.Equal(t, message.WorkRunning, h.work(t, started.ID).State)
			waiting, err := h.begin(t, d)
			require.NoError(t, err)
			own := h.send(t, "the owner's words")

			h.flip(t, true)
			h.finish(t, started.ID, v1alpha1.OutcomeCancelled)
			h.deliver(t)

			assert.Equal(t, message.WorkStopped, h.work(t, started.ID).State)
			assert.Equal(t, message.WorkStopped, h.work(t, waiting.ID).State)
			_, given := h.inputs.Load(waiting.ID)
			assert.False(t, given, "one that waited is never given")
			_, given = h.inputs.Load(own.ID)
			assert.True(t, given, "the owner's own goes on")
			assert.Equal(t, message.WorkWaiting, h.work(t, own.ID).State)
		})
	}
}

func TestStopSwitch_LeavesARunningWorkTheOwnerBegan(t *testing.T) {
	h := newHub(t)
	m := h.running(t, "one")

	h.flip(t, true)
	h.deliver(t)

	assert.Equal(t, message.WorkRunning, h.work(t, m.ID).State)
	assert.Zero(t, h.stops)
}

func TestStopSwitch_LeavesAnAutomationsWorkTheOwnerRanAgain(t *testing.T) {
	h := newHub(t)
	first, err := h.begin(t, message.Draft{Automation: "a-1"})
	require.NoError(t, err)
	h.flip(t, true)

	again, err := h.Send(t.Context(), message.Draft{Sender: participant.OwnerID, Recipient: "mira", Again: first.ID})
	require.NoError(t, err, "running it again is the owner's press")
	h.flip(t, true)
	h.deliver(t)

	assert.Equal(t, message.WorkStopped, h.work(t, first.ID).State)
	_, given := h.inputs.Load(again.ID)
	assert.True(t, given)
}

func TestStopSwitch_StaysAsSetAndStillStopsAfterARestart(t *testing.T) {
	h := newHub(t)
	m, err := h.begin(t, message.Draft{Automation: "a-1"})
	require.NoError(t, err)
	h.deliver(t)
	// The daemon cannot be asked as the switch is turned on.
	h.cut = true
	h.flip(t, true)
	h.close()
	h.start(t)
	h.cut = false

	held, err := h.StopSwitch(t.Context())
	require.NoError(t, err)
	assert.True(t, held.On)
	assert.Zero(t, held.ReleasedAt)
	_, err = h.begin(t, message.Draft{Automation: "a-1"})
	require.ErrorIs(t, err, message.ErrStopped)
	h.deliver(t)
	assert.Equal(t, 1, h.stops, "the stop is sent once the daemon can be asked")
	assert.Equal(t, message.WorkStopped, h.work(t, m.ID).State)

	h.flip(t, false)
	h.close()
	h.start(t)
	held, err = h.StopSwitch(t.Context())
	require.NoError(t, err)
	assert.False(t, held.On)
	assert.NotZero(t, held.ReleasedAt)
}

func TestStopSwitch_GivesNoTaskWhoseStopTheDaemonRefusedWhileItIsOn(t *testing.T) {
	// The hub is admitted to the daemon and is not its place owner.
	h := newHubOf(t, os.Getuid()+1)
	m, err := h.begin(t, message.Draft{ByItself: true})
	require.NoError(t, err)
	h.flip(t, true)
	own := h.send(t, "the owner's words")

	h.deliver(t)
	_, given := h.inputs.Load(m.ID)
	assert.False(t, given)
	_, given = h.inputs.Load(own.ID)
	assert.True(t, given, "it holds up none of the owner's words")

	h.finish(t, own.ID, v1alpha1.OutcomeDone)
	h.flip(t, false)
	h.deliver(t)
	_, given = h.inputs.Load(m.ID)
	assert.True(t, given, "control: the switch alone held it")
}

func TestStopSwitch_IsTurnedAndReadUnderTheLockATaskStartsUnder(t *testing.T) {
	h := newHub(t)
	turned, started := make(chan error, 1), make(chan error, 1)
	require.NoError(t, h.Deciding(func() error {
		go func() { turned <- h.SetStopSwitch(t.Context(), true) }()
		select {
		case err := <-turned:
			assert.Fail(t, "it is turned while a task may be starting")
			turned <- err
		case <-time.After(100 * time.Millisecond):
		}
		return nil
	}))
	require.NoError(t, <-turned, "control: it is turned once none is")

	h.flip(t, false)
	require.NoError(t, h.Deciding(func() error {
		go func() {
			_, err := h.begin(t, message.Draft{ByItself: true})
			started <- err
		}()
		// Long enough for the sender to come to the lock.
		time.Sleep(100 * time.Millisecond)
		return h.kept.SetStopSwitch(t.Context(), true, time.Now())
	}))
	assert.ErrorIs(t, <-started, message.ErrStopped, "it reads the switch once it holds the lock")
}

// stoppedLines answers the lines of noor's chat that say what it does not start
// on.
func (h *hub) stoppedLines(t *testing.T) []*message.Woke {
	t.Helper()
	all, err := h.Conversation(t.Context(), participant.OwnerID, "noor")
	require.NoError(t, err)
	var held []*message.Woke
	for _, e := range all {
		if e.Woke != nil && e.Woke.Stopped {
			held = append(held, e.Woke)
		}
	}
	return held
}

func TestStopSwitch_SaysWhichMessagesStartNothingWhileItIsOn(t *testing.T) {
	h, start := working(t)
	h.flip(t, true)
	h.mail(t, start, "one")
	h.mail(t, start, "two")
	h.deliver(t)

	assert.Equal(t, []*message.Woke{{Messages: 2, Names: []string{"mira"}, Stopped: true}}, h.stoppedLines(t))
	assert.Empty(t, h.wakes(t, "noor"))

	h.flip(t, false)
	h.deliver(t)
	assert.Empty(t, h.stoppedLines(t))
	assert.Len(t, h.wakes(t, "noor"), 1, "they wake it once the switch is off")
}
