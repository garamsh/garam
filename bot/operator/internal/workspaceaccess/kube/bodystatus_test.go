package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"

	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

func TestPluginStatus_SaysWhyABodyDoesNotRunAndTakesItBack(t *testing.T) {
	const ready = "bot.garam.sh/BodyReady"
	bot := workspaceaccess.Bot{Namespace: "bots", Name: "mira"}
	scheme := runtime.NewScheme()
	require.NoError(t, botv1.AddToScheme(scheme))
	declared := &botv1.Bot{Namespace: bot.Namespace, Name: bot.Name, UID: "uid-mira"}
	declared.Status.Conditions = []metav1.Condition{{
		Type: botv1.ConditionRunning, Status: metav1.ConditionTrue, Reason: "Running",
		LastTransitionTime: metav1.Unix(1, 0),
	}}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(declared).WithStatusSubresource(declared).Build()
	status := kube.PluginStatus{Client: c}
	held := func() []metav1.Condition {
		var read botv1.Bot
		require.NoError(t, c.Get(t.Context(), client.ObjectKey{Namespace: bot.Namespace, Name: bot.Name}, &read))
		return read.Status.Conditions
	}

	pending := &workspace.Status{Phase: workspace.PhasePending, Reason: "no body is made: the computer has no node API yet"}
	require.NoError(t, status.WriteBody(t.Context(), bot, "uid-mira", pending))

	condition := apimeta.FindStatusCondition(held(), ready)
	require.NotNil(t, condition)
	assert.Equal(t, metav1.ConditionFalse, condition.Status)
	assert.Equal(t, pending.Reason, condition.Message)
	assert.NotNil(t, apimeta.FindStatusCondition(held(), botv1.ConditionRunning), "the manager's condition is kept")

	// A connector that started again does not know why: what was said stays.
	require.NoError(t, status.WriteBody(t.Context(), bot, "uid-mira", &workspace.Status{Phase: workspace.PhaseStopped}))
	assert.Equal(t, pending.Reason, apimeta.FindStatusCondition(held(), ready).Message)

	require.NoError(t, status.WriteBody(t.Context(), bot, "uid-mira", &workspace.Status{Phase: workspace.PhaseRunning}))
	assert.Equal(t, metav1.ConditionTrue, apimeta.FindStatusCondition(held(), ready).Status)

	require.NoError(t, status.WriteBody(t.Context(), bot, "uid-other", nil))
	assert.NotNil(t, apimeta.FindStatusCondition(held(), ready), "a Bot made again is left alone")

	require.NoError(t, status.WriteBody(t.Context(), bot, "uid-mira", nil))
	assert.Nil(t, apimeta.FindStatusCondition(held(), ready))
}
