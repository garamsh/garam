package worker_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/garamsh/garam/garam-desktop/internal/message"
	"github.com/garamsh/garam/garam-desktop/internal/worker"
)

func TestNext_EveryStateWithEveryEvent(t *testing.T) {
	const (
		working   = worker.StateWorking
		waiting   = worker.StateWaiting
		asking    = worker.StateAsking
		done      = worker.StateDone
		failed    = worker.StateFailed
		stopped   = worker.StateStopped
		dismissed = worker.StateDismissed
		refused   = worker.State("")
	)
	states := []worker.State{working, waiting, asking, done, failed, stopped, dismissed}
	// The columns follow states.
	table := []struct {
		event worker.Event
		to    []worker.State
	}{
		{worker.Event{Kind: worker.EventQueued}, []worker.State{working, waiting, waiting, waiting, waiting, waiting, refused}},
		{worker.Event{Kind: worker.EventBegan}, []worker.State{working, working, refused, refused, refused, refused, refused}},
		{worker.Event{Kind: worker.EventHeld, Why: worker.WhySignIn}, []worker.State{waiting, waiting, refused, refused, refused, refused, refused}},
		{worker.Event{Kind: worker.EventAsked}, []worker.State{asking, asking, refused, refused, refused, refused, refused}},
		{worker.Event{Kind: worker.EventFinished}, []worker.State{done, done, refused, refused, refused, refused, refused}},
		{worker.Event{Kind: worker.EventFailed, Why: worker.WhyEngine}, []worker.State{failed, failed, refused, refused, refused, refused, refused}},
		{worker.Event{Kind: worker.EventStopped, Why: worker.WhyByPerson}, []worker.State{stopped, stopped, stopped, done, failed, stopped, refused}},
		{worker.Event{Kind: worker.EventDismissed, Why: worker.WhyByLead}, []worker.State{dismissed, dismissed, dismissed, dismissed, dismissed, dismissed, refused}},
	}
	for _, row := range table {
		for i, from := range states {
			got, err := worker.Next(worker.Status{State: from}, row.event, time.Unix(1, 0))
			if row.to[i] == refused {
				assert.ErrorIs(t, err, worker.ErrState, "%s of %s", row.event.Kind, from)
				assert.Equal(t, from, got.State, "%s of %s", row.event.Kind, from)
				continue
			}
			assert.NoError(t, err, "%s of %s", row.event.Kind, from)
			assert.Equal(t, row.to[i], got.State, "%s of %s", row.event.Kind, from)
		}
	}
}

func TestNext_RefusesAReasonOfAnotherKind(t *testing.T) {
	for _, e := range []worker.Event{
		{Kind: worker.EventHeld},
		{Kind: worker.EventHeld, Why: worker.WhyMemory},
		{Kind: worker.EventFailed},
		{Kind: worker.EventStopped, Why: worker.WhyIdle},
		{Kind: worker.EventDismissed, Why: worker.WhyStopSwitch},
		{Kind: "merged"},
	} {
		_, err := worker.Next(worker.Status{State: worker.StateWorking}, e, time.Unix(1, 0))
		assert.ErrorIs(t, err, worker.ErrState, "%+v", e)
	}
}

func TestNext_KeepsSinceWhileNothingChanges(t *testing.T) {
	first, later := time.Unix(1, 0), time.Unix(9, 0)
	held := worker.Event{Kind: worker.EventHeld, Why: worker.WhyUsageLimit, Until: time.Unix(100, 0)}
	s, err := worker.Next(worker.Status{State: worker.StateWorking}, held, first)
	assert.NoError(t, err)
	assert.Equal(t, worker.Status{State: worker.StateWaiting, Why: worker.WhyUsageLimit, Until: held.Until, Since: first}, s)
	again, err := worker.Next(s, held, later)
	assert.NoError(t, err)
	assert.Equal(t, s, again)
	held.Until = time.Unix(200, 0)
	moved, err := worker.Next(s, held, later)
	assert.NoError(t, err)
	assert.Equal(t, later, moved.Since)
}

func TestWorker_CheckRefusesWhatMayNotStart(t *testing.T) {
	good := worker.Worker{
		ID: "w1", Bot: "scout", Chat: "scout", SideBot: "scout-w1", Name: "tests", Work: "run them", StartedBy: "task1",
		Beginner: worker.Beginner{Kind: worker.BeginnerOwner},
	}
	assert.NoError(t, good.Check())
	secret := []worker.Item{{Kind: worker.ItemSecret, ID: "s1", Name: "token"}}
	connector := []worker.Item{{Kind: worker.ItemConnector, ID: "c1", Name: "mail"}}
	connection := []worker.Item{{Kind: worker.ItemConnection, ID: "o1", Name: "crm"}}

	automation := good
	automation.Beginner = worker.Beginner{Kind: worker.BeginnerAutomation, ID: "a1"}
	automation.Given = connector
	assert.NoError(t, automation.Check(), "control: an automation gives connectors")
	automation.Given = connection
	assert.NoError(t, automation.Check(), "control: and the organization's connections")
	holding := good
	holding.Given = secret
	assert.NoError(t, holding.Check(), "control: the owner's turn gives secrets")

	for name, change := range map[string]func(*worker.Worker){
		"an automation's secret":    func(w *worker.Worker) { *w = automation; w.Given = secret },
		"a marked one's secret":     func(w *worker.Worker) { w.Marks, w.Given = message.MarkOutside, secret },
		"a marked one's tool":       func(w *worker.Worker) { w.Marks, w.Given = message.MarkOutside, connector },
		"a marked one's connection": func(w *worker.Worker) { w.Marks, w.Given = message.MarkOutside, connection },
		"no such item":              func(w *worker.Worker) { w.Given = []worker.Item{{Kind: "key"}} },
		"an owner with an ID":       func(w *worker.Worker) { w.Beginner.ID = "x" },
		"a bot without an ID":       func(w *worker.Worker) { w.Beginner = worker.Beginner{Kind: worker.BeginnerBot} },
		"no such beginner":          func(w *worker.Worker) { w.Beginner.Kind = "member" },
		"no name":                   func(w *worker.Worker) { w.Name = "" },
		"no turn that started it":   func(w *worker.Worker) { w.StartedBy = "" },
	} {
		w := good
		change(&w)
		assert.ErrorIs(t, w.Check(), worker.ErrInvalid, name)
	}
}
