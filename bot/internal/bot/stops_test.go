package bot_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1/agentfake"
	"github.com/garamsh/garam/bot/internal/bot"
)

// runStopping runs a driver at p on source with the stops of a place.
func runStopping(t *testing.T, p *adapterPlace, source bot.MessageSource, tasks bot.TaskReporter, stops *bot.Stops) {
	t.Helper()
	driver, err := bot.NewDriver(bot.DriverConfig{
		Bot: driverBot(agentfake.Harness), Place: p, Messages: source, Tasks: tasks, Stops: stops, Sleep: (&sleeps{}).sleep,
	})
	require.NoError(t, err)
	runUntilCleanup(t, driver)
}

func TestDriver_NeverBeginsAStoppedMessage(t *testing.T) {
	p := startAdapter(t)
	mailbox, told, stops := newFakeMailbox(), &taskReports{}, &bot.Stops{}
	stops.Set([]string{"1"})
	runStopping(t, p, mailbox, told, stops)
	mailbox.order("1", "do not")
	mailbox.order("2", "do")

	require.Eventually(t, func() bool { return len(told.all()) == 4 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, []string{"started Message", "ended cancelled", "started Message", "ended done"}, told.all())
	given := p.tasksGiven()
	require.Len(t, given, 1)
	assert.Equal(t, "2", given[0].ID)
}

func TestDriver_StopsTheTaskOfAMessageStoppedWhileItRuns(t *testing.T) {
	p := startAdapter(t)
	mailbox, told, stops := newFakeMailbox(), &taskReports{}, &bot.Stops{}
	runStopping(t, p, mailbox, told, stops)
	mailbox.order("1", agentfake.HoldText)
	require.Eventually(t, taskRunning(p, "1"), 5*time.Second, time.Millisecond)

	stops.Set([]string{"1"})

	// Well within the time a read of events is held.
	require.Eventually(t, func() bool { return len(told.all()) == 2 }, 5*time.Second, time.Millisecond)
	assert.Equal(t, []string{"started Message", "ended cancelled"}, told.all())
}

func TestDriver_SaysNothingForTheBotWhereAStoppedTurnSaidNothing(t *testing.T) {
	g := startGaram(t, time.Now)
	out := &logs{}
	source := chatBot(t, g, out)
	p := startAdapter(t)
	stops := &bot.Stops{}
	stops.Set([]string{"turn-1"})
	runStopping(t, p, source, &taskReports{}, stops)

	g.chatPost(turn{id: "turn-1", sender: person, body: "ping"}, turn{id: "turn-2", sender: person, body: "and again"})
	require.Eventually(t, func() bool { acked, _ := g.chatRecord(); return len(acked) == 2 }, 10*time.Second, time.Millisecond)

	_, replies := g.chatRecord()
	assert.Equal(t, map[string]string{"turn-2": "and again"}, replies)
}
