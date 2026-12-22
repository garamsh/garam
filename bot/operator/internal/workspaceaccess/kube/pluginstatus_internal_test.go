package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

func TestWithServices_SetsKeepsAndRemovesTheServicesConditionAndLeavesTheOthers(t *testing.T) {
	running := metav1.Condition{Type: botv1.ConditionRunning, Status: metav1.ConditionTrue, Reason: "Running"}
	bot := botv1.Bot{
		ObjectMeta: metav1.ObjectMeta{Generation: 3},
		Status:     botv1.BotStatus{Conditions: []metav1.Condition{running}},
	}

	got, changed := withServices(bot, &workspaceaccess.ServicesReport{
		Unavailable: []string{"codehub", "wiki"}, Reason: botv1.ReasonRoutesUnreadable,
	})
	require.True(t, changed)
	require.Len(t, got, 2)
	assert.Equal(t, running, got[0], "the manager's condition is kept as it was")
	assert.Equal(t, botv1.ConditionServicesAvailable, got[1].Type)
	assert.Equal(t, metav1.ConditionFalse, got[1].Status)
	assert.Equal(t, botv1.ReasonRoutesUnreadable, got[1].Reason)
	assert.Equal(t, int64(3), got[1].ObservedGeneration)
	assert.Contains(t, got[1].Message, "codehub, wiki")
	assert.Contains(t, got[1].Message, "readRoutes")

	bot.Status.Conditions = got
	_, changed = withServices(bot, &workspaceaccess.ServicesReport{
		Unavailable: []string{"codehub", "wiki"}, Reason: botv1.ReasonRoutesUnreadable,
	})
	assert.False(t, changed, "the same report changes nothing, so the Bot is not written")

	reached, changed := withServices(bot, &workspaceaccess.ServicesReport{})
	require.True(t, changed)
	assert.Equal(t, metav1.ConditionTrue, reached[1].Status)
	assert.Equal(t, botv1.ReasonServicesReached, reached[1].Reason)

	bot.Status.Conditions = reached
	removed, changed := withServices(bot, nil)
	require.True(t, changed)
	assert.Equal(t, []metav1.Condition{running}, removed)
	_, changed = withServices(botv1.Bot{}, nil)
	assert.False(t, changed, "a Bot with no such condition and none to set is left alone")
}
