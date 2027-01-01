package kube_test

import (
	"context"
	"errors"
	"testing"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/enginechange/kube"
)

var mira = enginechange.Bot{Namespace: "team-a", Name: "mira", UID: "mira-uid"}

func TestWords_AreTheBotsConditionBesideTheOthers(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, botv1.AddToScheme(scheme))
	running := metav1.Condition{Type: botv1.ConditionRunning, Status: metav1.ConditionTrue, Reason: "Running"}
	bot := &botv1.Bot{
		Namespace: "team-a", Name: "mira", UID: "mira-uid", Generation: 7,
		Spec:   botv1.BotSpec{Agent: botv1.Agent{Harness: enginechange.Body}},
		Status: botv1.BotStatus{ObservedGeneration: 6, Conditions: []metav1.Condition{running}},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(bot).WithStatusSubresource(bot).Build()
	words := kube.Words{Client: c}

	read, err := words.Live(t.Context(), mira)
	require.NoError(t, err)
	assert.Equal(t, enginechange.Live{Engine: enginechange.Body, Generation: 7, Observed: 6, Version: read.Version}, read)
	require.NoError(t, words.SetWord(t.Context(), mira, read, enginechange.Body))

	held := &botv1.Bot{}
	require.NoError(t, c.Get(t.Context(), client.ObjectKeyFromObject(bot), held))
	require.Len(t, held.Status.Conditions, 2)
	assert.Equal(t, running.Type, held.Status.Conditions[0].Type)
	assert.True(t, enginechange.Ready(held.Status.Conditions, 7, enginechange.Body))
	require.Error(t, words.SetWord(t.Context(), mira, read, ""), "the Bot is no longer as it was read")

	read, err = words.Live(t.Context(), mira)
	require.NoError(t, err)
	assert.Equal(t, enginechange.Body, read.Word)
	assert.Equal(t, int64(7), read.WordAt)
	require.NoError(t, words.SetWord(t.Context(), mira, read, ""))
	require.NoError(t, c.Get(t.Context(), client.ObjectKeyFromObject(bot), held))
	assert.Len(t, held.Status.Conditions, 1)

	require.NoError(t, c.Get(t.Context(), client.ObjectKeyFromObject(bot), held))
	held.Annotations = map[string]string{enginechange.AnnotationNow: "7"}
	require.NoError(t, c.Update(t.Context(), held))
	read, err = words.Live(t.Context(), mira)
	require.NoError(t, err)
	assert.Equal(t, int64(7), read.Now)
	require.NoError(t, words.SetWaiting(t.Context(), mira, read, "It waits."))
	require.NoError(t, c.Get(t.Context(), client.ObjectKeyFromObject(bot), held))
	assert.Len(t, held.Status.Conditions, 2)
	assert.False(t, enginechange.Ready(held.Status.Conditions, 7, "It waits."), "what it waits for is no word")
	read, err = words.Live(t.Context(), mira)
	require.NoError(t, err)
	assert.Equal(t, "It waits.", read.Waiting)
	assert.Empty(t, read.Word)
	require.NoError(t, words.SetWord(t.Context(), mira, read, ""))
	require.NoError(t, c.Get(t.Context(), client.ObjectKeyFromObject(bot), held))
	assert.Len(t, held.Status.Conditions, 1)

	again := mira
	again.UID = "another"
	_, err = words.Live(t.Context(), again)
	require.Error(t, err, "a Bot made again under the name is another")
}

// runs answers err to each read.
type runs struct{ err error }

func (r runs) Runs(context.Context, workspace.Name) (string, error) { return "kept", r.err }

func (r runs) SetRuns(context.Context, workspace.Name, string, string) error { return r.err }

func TestRecords_TellAWorkspaceThatIsNotThereFromOneThatCannotBeRead(t *testing.T) {
	text, there, err := kube.Records{Runs: runs{}}.Record(t.Context(), "w-mira")
	require.NoError(t, err)
	assert.True(t, there)
	assert.Equal(t, "kept", text)

	_, there, err = kube.Records{Runs: runs{err: workspace.ErrNotFound}}.Record(t.Context(), "w-mira")
	require.NoError(t, err)
	assert.False(t, there)

	_, _, err = kube.Records{Runs: runs{err: errors.New("no answer")}}.Record(t.Context(), "w-mira")
	require.Error(t, err)
}
