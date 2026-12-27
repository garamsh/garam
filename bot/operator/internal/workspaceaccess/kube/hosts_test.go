package kube_test

import (
	"context"
	"testing"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

// hostingPod is mira's Pod as the manager makes it, with interface 9's credential projected.
func hostingPod() *corev1.Pod {
	pod := botPod()
	pod.Labels = map[string]string{"app.kubernetes.io/name": "garam-bot"}
	pod.Spec.Volumes = []corev1.Volume{{Name: "credential", Projected: &corev1.ProjectedVolumeSource{
		Sources: []corev1.VolumeProjection{
			{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Audience: "garam-workspace"}},
			{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Audience: "garam-hosting"}},
		},
	}}}
	return pod
}

func hostedBot(conditions ...metav1.Condition) *botv1.Bot {
	return &botv1.Bot{
		Namespace: team, Name: mira, UID: botUID, Generation: 4,
		Status: botv1.BotStatus{ObservedGeneration: 4, Conditions: conditions},
	}
}

func hostsOf(t *testing.T, bot *botv1.Bot, pods ...runtime.Object) kube.Hosts {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, botv1.AddToScheme(scheme))
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(bot).WithStatusSubresource(bot).Build()
	return kube.Hosts{Reader: c, Pods: kubefake.NewClientset(pods...), Status: c}
}

func TestHosts_ReadsWhatRunsTheBotAndWhyItDoesNot(t *testing.T) {
	ended := func(code int32, message string) func(*corev1.Pod) {
		return func(p *corev1.Pod) {
			p.Status.ContainerStatuses[1].State = corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}
			p.Status.ContainerStatuses[1].LastTerminationState.Terminated = &corev1.ContainerStateTerminated{ExitCode: code, Message: message}
		}
	}
	for name, tt := range map[string]struct {
		pod       func(*corev1.Pod)
		container string
		silent    bool
		ended     workspaceaccess.Ended
	}{
		"it runs": {container: runtimeID},
		"a Pod with no credential of interface 9": {
			pod: func(p *corev1.Pod) { p.Spec.Volumes[0].Projected.Sources = p.Spec.Volumes[0].Projected.Sources[:1] }, container: runtimeID, silent: true,
		},
		"a Bot the runtime refuses":    {pod: ended(1, "BotInvalid: no harness"), ended: workspaceaccess.Ended{Reason: "BotInvalid", Message: "no harness"}},
		"a reason STA-2 does not name": {pod: ended(1, "OutOfInk: refill"), ended: workspaceaccess.Ended{Reason: "Failed", Message: "refill"}},
		"an end that is no failure":    {pod: ended(0, ""), ended: workspaceaccess.Ended{Reason: "Stopped", Message: "The bot's process ended."}},
		"a Pod being deleted": {
			pod: func(p *corev1.Pod) {
				p.DeletionTimestamp = &metav1.Time{Time: time.Now()}
				p.Finalizers = []string{"test/held"}
			},
			ended: workspaceaccess.Ended{Reason: "Stopped", Message: "The bot's process is ending."},
		},
	} {
		t.Run(name, func(t *testing.T) {
			pod := hostingPod()
			if tt.pod != nil {
				tt.pod(pod)
			}
			got, err := hostsOf(t, hostedBot(), pod).Hosts(t.Context(), team)
			require.NoError(t, err)
			require.Len(t, got, 1)
			assert.Equal(t, workspaceaccess.Bot{Namespace: team, Name: mira}, got[0].Bot)
			assert.True(t, got[0].Exists)
			assert.Equal(t, !tt.silent, got[0].Reports)
			assert.Equal(t, tt.container, got[0].Container)
			assert.Equal(t, tt.ended, got[0].Ended)
		})
	}
}

func TestHosts_LeavesOutABotGaramDidNotDeclare(t *testing.T) {
	h := hostsOf(t, hostedBot(), hostingPod())
	h.Record = func() string { return "record" }
	got, err := h.Hosts(t.Context(), team)
	require.NoError(t, err)
	assert.Empty(t, got, "the manager writes its condition")
}

// Every pass asks it of every Bot, so one whose condition stands costs the API server nothing.
func TestHosts_ReadsABotLiveOnlyWhereItsCachedConditionDiffers(t *testing.T) {
	bot := workspaceaccess.Bot{Namespace: team, Name: mira}
	holds := func(reason string) *botv1.Bot {
		return hostedBot(metav1.Condition{Type: botv1.ConditionAvailable, Status: metav1.ConditionFalse, Reason: reason,
			ObservedGeneration: 4, LastTransitionTime: metav1.Now()})
	}
	h := hostsOf(t, holds("Starting"))
	live := 0
	h.Status = interceptor.NewClient(hostsOf(t, holds("Starting")).Status.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, o client.Object, opts ...client.GetOption) error {
			live++
			return c.Get(ctx, key, o, opts...)
		},
	})

	require.NoError(t, h.WriteAvailable(t.Context(), bot, botUID, &workspaceaccess.Available{Reason: "Starting", Generation: 4}))
	assert.Zero(t, live)
	require.NoError(t, h.WriteAvailable(t.Context(), bot, botUID, &workspaceaccess.Available{Reason: "Queued", Generation: 4}))
	assert.Equal(t, 1, live, "control: a condition that changes")
	var got botv1.Bot
	require.NoError(t, h.Status.Get(t.Context(), client.ObjectKey{Namespace: team, Name: mira}, &got))
	assert.Equal(t, "Queued", apimeta.FindStatusCondition(got.Status.Conditions, botv1.ConditionAvailable).Reason)
}

func TestHosts_WritesTheAvailableConditionAloneAndKeepsTheOthers(t *testing.T) {
	running := metav1.Condition{Type: botv1.ConditionRunning, Status: metav1.ConditionTrue, Reason: "Running", ObservedGeneration: 4,
		LastTransitionTime: metav1.NewTime(time.Unix(1_800_000_000, 0))}
	h := hostsOf(t, hostedBot(running), hostingPod())
	bot := workspaceaccess.Bot{Namespace: team, Name: mira}
	read := func() []metav1.Condition {
		var got botv1.Bot
		require.NoError(t, h.Status.Get(t.Context(), client.ObjectKey{Namespace: team, Name: mira}, &got))
		return got.Status.Conditions
	}

	require.NoError(t, h.WriteAvailable(t.Context(), bot, "an earlier one", &workspaceaccess.Available{Reason: "Available"}))
	require.Len(t, read(), 1, "a Bot made again since it was read")

	require.NoError(t, h.WriteAvailable(t.Context(), bot, botUID, &workspaceaccess.Available{Reason: "Available", Generation: 4}))
	written := apimeta.FindStatusCondition(read(), botv1.ConditionAvailable)
	require.NotNil(t, written)
	assert.Equal(t, metav1.ConditionTrue, written.Status)
	assert.Equal(t, int64(4), written.ObservedGeneration)

	require.NoError(t, h.WriteAvailable(t.Context(), bot, botUID, &workspaceaccess.Available{Reason: "Queued", Message: "no room", Generation: 4}))
	written = apimeta.FindStatusCondition(read(), botv1.ConditionAvailable)
	assert.Equal(t, metav1.ConditionFalse, written.Status)
	assert.Equal(t, "Queued", written.Reason)

	require.NoError(t, h.WriteAvailable(t.Context(), bot, botUID, nil))
	require.Len(t, read(), 1)
	assert.Equal(t, running.Reason, read()[0].Reason)
	assert.True(t, running.LastTransitionTime.Equal(&read()[0].LastTransitionTime))
}
