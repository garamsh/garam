package workspaceaccess_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/api/declaration/v1alpha1/conformance/reader"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess/kube"
)

// connectorStatus is the connector as interface 1's reader suite drives it: a Bot's process reports over
// interface 9 to the server, and the status is the one the connector then holds in the API server. The
// Running condition beside it is the manager's to write, whose own suite is internal/controller's.
type connectorStatus struct{ t *testing.T }

func (c connectorStatus) Status(ctx context.Context, bot botv1.Bot, running bool) botv1.BotStatus {
	t := c.t
	scheme := runtime.NewScheme()
	require.NoError(t, botv1.AddToScheme(scheme))
	held := bot.DeepCopy()
	held.Namespace, held.Name, held.ResourceVersion = watched, mira, ""
	runs, why := metav1.ConditionFalse, "TheManagers"
	switch {
	case running:
		runs = metav1.ConditionTrue
	case bot.Spec.Paused():
		why = botv1.ReasonPaused
	}
	held.Status.ObservedGeneration = bot.Generation
	apimeta.SetStatusCondition(&held.Status.Conditions, metav1.Condition{
		Type: botv1.ConditionRunning, Status: runs, Reason: why, ObservedGeneration: bot.Generation,
	})
	written := &lateHosts{}
	h := newHarness(t, options{hosts: written})
	declared := h.bot()
	held.UID = types.UID(declared.UID)
	p := h.instanceIn(watched, declared, forHosting)
	container := corev1.ContainerStatus{Name: kube.RuntimeContainer, ContainerID: p.pod.Container}
	if running {
		container.State.Running = &corev1.ContainerStateRunning{StartedAt: metav1.Now()}
	} else {
		container.State.Terminated = &corev1.ContainerStateTerminated{ExitCode: 1, Message: "Failed: the process ended."}
	}
	yes := true
	api := fake.NewClientBuilder().WithScheme(scheme).WithObjects(held).WithStatusSubresource(held).Build()
	pods := kubefake.NewClientset(&corev1.Pod{
		Namespace: watched, Name: "mira-0", UID: types.UID(p.pod.UID),
		Labels:          map[string]string{"app.kubernetes.io/name": "garam-bot"},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: "StatefulSet", Name: mira, Controller: &yes}},
		Spec: corev1.PodSpec{ServiceAccountName: mira, Volumes: []corev1.Volume{{
			Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{{
				ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Audience: hosting.ClusterAudience},
			}}},
		}}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{container}},
	})
	written.kube.Store(&kube.Hosts{Reader: api, Pods: pods, Status: api})
	if running {
		report := reportOf(available)
		report.ObservedGeneration = bot.Generation
		require.Equal(t, http.StatusNoContent, p.call(http.MethodPut, reportPath(mira), report).status)
	}
	var got botv1.Bot
	settled := "Failed"
	if running {
		settled = available
	}
	if bot.Spec.Paused() {
		settled = botv1.ReasonPaused
	}
	// What did not settle is left to the suite to refuse.
	for deadline := time.Now().Add(reporting); time.Now().Before(deadline); time.Sleep(every) {
		require.NoError(t, api.Get(ctx, client.ObjectKeyFromObject(held), &got))
		if c := apimeta.FindStatusCondition(got.Status.Conditions, botv1.ConditionAvailable); c != nil && c.Reason == settled {
			break
		}
	}
	return got.Status
}

// lateHosts is kube.Hosts from when it is set: the Bot and its Pod take their identities from the service
// that judges them, which already runs.
type lateHosts struct{ kube atomic.Pointer[kube.Hosts] }

func (l *lateHosts) Hosts(ctx context.Context, namespace string) ([]workspaceaccess.Host, error) {
	if h := l.kube.Load(); h != nil {
		return h.Hosts(ctx, namespace)
	}
	return nil, nil
}

func (l *lateHosts) WriteAvailable(ctx context.Context, bot workspaceaccess.Bot, uid string, want *workspaceaccess.Available) error {
	return l.kube.Load().WriteAvailable(ctx, bot, uid, want)
}

func TestConnector_SetsAvailableAsInterface1sReaderSuiteHolds(t *testing.T) {
	reader.Run(t, reader.Readers{Status: connectorStatus{t: t}, SetsAvailable: true})
}
