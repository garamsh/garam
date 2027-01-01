package daemon

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/meta"

	"github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	declaration "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
)

// declares declares the Bot with words, members of its spec.
func (p *stopped) declares(words string) {
	p.Helper()
	_, _, err := p.PutObject(v1alpha1.KindBot, "ada", []byte(`{"apiVersion":"bot.garam.sh/v1alpha1","kind":"Bot","metadata":{"name":"ada"},`+
		`"spec":{"persona":{"role":"Helper"},"agent":{"harness":"claude-code"},`+
		`"workspaces":[{"name":"main","template":{"lifetime":"Bot"}}]`+words+`}}`), Precondition{})
	require.NoError(p, err)
}

// available is the reason of the Bot's Available condition.
func (p *stopped) available() string {
	p.Helper()
	e, err := p.Object(v1alpha1.KindBot, "ada")
	require.NoError(p, err)
	var bot declaration.Bot
	require.NoError(p, json.Unmarshal(e.Object, &bot))
	condition := meta.FindStatusCondition(bot.Status.Conditions, declaration.ConditionAvailable)
	require.NotNil(p, condition)
	return condition.Reason
}

func (p *stopped) uid() string {
	p.Helper()
	bot, ok, err := p.AccessBot("ada")
	require.NoError(p, err)
	require.True(p, ok)
	return bot.UID
}

const (
	stopWord  = `,"workspaceStop":"2027-01-01T00:00:10Z"`
	startWord = `,"workspaceStart":"2027-01-01T00:00:11Z"`
)

// A Bot its declaration has stop ends its task in hand and takes no other, and nothing starts it but a later start:
// no message, no restart of the daemon and no start through the local API (interface 1 PAUSE-1).
func TestPause_ABotStoppedByItsDeclarationEndsItsTaskAndIsStartedByALaterStartAlone(t *testing.T) {
	p := newStopped(t)
	p.takes("first")
	p.begins("child-1", "first")
	uid := p.uid()

	p.declares(stopWord)
	assigned, _ := p.Assignment()
	require.Len(t, assigned.Bots, 1, "its task in hand goes on")
	assert.True(t, assigned.Bots[0].Drain, "it takes no other")
	assert.Equal(t, "first", assigned.Bots[0].Resume, "its part, which starts anew, takes up the task in hand")
	assert.Equal(t, declaration.ReasonPaused, p.available())
	assert.True(t, p.KeepsWorkspace("ada", uid))

	p.takes("second")
	require.NoError(t, p.ReportTask("child-1", "ada", "t-child-1first",
		hosting.Task{Summary: "hello", Message: "first", Outcome: v1alpha1.OutcomeDone}))
	off := func(why string) {
		t.Helper()
		assigned, _ := p.Assignment()
		assert.Empty(t, assigned.Bots, why)
		_, held, err := p.AccessBot("ada")
		require.NoError(t, err)
		assert.False(t, held, "no workspace is acquired for it: "+why)
		assert.False(t, p.KeepsWorkspace("ada", uid), "its workspace is to stop: "+why)
		assert.Equal(t, declaration.ReasonPaused, p.available(), why)
	}
	off("its task has ended")
	p.restarts("child-2")
	off("the daemon started again")
	_, err := p.SetStopped("ada", false)
	require.NoError(t, err)
	off("a start through the local API is another word")

	p.declares(stopWord + startWord)
	assigned, _ = p.Assignment()
	require.Len(t, assigned.Bots, 1, "a later start runs it again")
	assert.False(t, assigned.Bots[0].Drain)
	assert.NotEqual(t, declaration.ReasonPaused, p.available())
	m, err := p.Message("ada", "second")
	require.NoError(t, err)
	assert.Empty(t, m.Outcome, "the message that came meanwhile waits for it")
	assert.Nil(t, m.StartedAt)
}

// A paused Bot says so while every Bot is held for want of room, which ends and leaves it paused.
func TestPause_IsSaidAheadOfADiskThatIsAlmostFull(t *testing.T) {
	p := newStopped(t)
	p.declares(stopWord)

	p.SetNoRoom(true)
	assert.Equal(t, declaration.ReasonPaused, p.available())
	p.declares(stopWord + startWord)
	assert.Equal(t, v1alpha1.ReasonStopped, p.available(), "started again, it waits for room as any other")
	assigned, _ := p.Assignment()
	assert.Empty(t, assigned.Bots)

	p.declares(`,"workspaceStop":"2027-01-01T00:00:12Z"` + startWord)
	p.SetNoRoom(false)
	assert.Equal(t, declaration.ReasonPaused, p.available())
	assigned, _ = p.Assignment()
	assert.Empty(t, assigned.Bots)
}
