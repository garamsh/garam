package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// wikiName is a service named as a model provider is.
const wikiName = "wiki"

func TestWithServices_SetsKeepsAndRemovesTheServicesConditionAndLeavesTheOthers(t *testing.T) {
	running := metav1.Condition{Type: botv1.ConditionRunning, Status: metav1.ConditionTrue, Reason: "Running"}
	const generation = 3
	conditions := []metav1.Condition{running}

	got, changed := withServices(generation, conditions, &workspaceaccess.ServicesReport{
		Unavailable: []string{"codehub", wikiName}, ProviderNamed: []string{wikiName},
	})
	require.True(t, changed)
	require.Len(t, got, 2)
	assert.Equal(t, running, got[0], "the manager's condition is kept as it was")
	assert.Equal(t, botv1.ConditionServicesAvailable, got[1].Type)
	assert.Equal(t, metav1.ConditionFalse, got[1].Status)
	assert.Equal(t, botv1.ReasonNoRoute, got[1].Reason)
	assert.Equal(t, int64(generation), got[1].ObservedGeneration)
	assert.Contains(t, got[1].Message, "codehub, wiki")
	assert.Contains(t, got[1].Message, "ModelProvider of the cluster is named wiki")

	conditions = got
	_, changed = withServices(generation, conditions, &workspaceaccess.ServicesReport{
		Unavailable: []string{"codehub", wikiName}, ProviderNamed: []string{wikiName},
	})
	assert.False(t, changed, "the same report changes nothing, so the Bot is not written")

	reached, changed := withServices(generation, conditions, &workspaceaccess.ServicesReport{})
	require.True(t, changed)
	assert.Equal(t, metav1.ConditionTrue, reached[1].Status)
	assert.Equal(t, botv1.ReasonServicesReached, reached[1].Reason)

	conditions = reached
	removed, changed := withServices(generation, conditions, nil)
	require.True(t, changed)
	assert.Equal(t, []metav1.Condition{running}, removed)
	_, changed = withServices(generation, nil, nil)
	assert.False(t, changed, "a Bot with no such condition and none to set is left alone")
}
