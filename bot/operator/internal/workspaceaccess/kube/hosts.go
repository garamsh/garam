package kube

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	hosting "github.com/garamsh/garam/bot/api/hosting/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/termination"
	"github.com/garamsh/garam/bot/operator/internal/workload"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// Hosts reads the Bots of the watched namespaces from Reader, their Pods from the API server, and writes
// each Bot's Available condition through Status (interface 9 REP-3).
type Hosts struct {
	Reader client.Reader
	Pods   kubernetes.Interface
	// Status reads a Bot live and patches its status.
	Status client.Client
	// Record is Bots.Record: a Bot garam did not declare is none of the hosts.
	Record func() string
}

var _ workspaceaccess.Hosts = Hosts{}

// NewHosts reads the Bots from reader and the Pods through pods, and writes through a client of cfg.
func NewHosts(cfg *rest.Config, pods kubernetes.Interface, reader client.Reader) (Hosts, error) {
	c, err := statusClient(cfg)
	if err != nil {
		return Hosts{}, err
	}
	return Hosts{Reader: reader, Pods: pods, Status: c}, nil
}

// Hosts answers the Bots of namespace, each with the Pod of its StatefulSet of one.
func (h Hosts) Hosts(ctx context.Context, namespace string) ([]workspaceaccess.Host, error) {
	var bots botv1.BotList
	if err := h.Reader.List(ctx, &bots, client.InNamespace(namespace)); err != nil {
		return nil, fmt.Errorf("list the Bots of %s: %w", namespace, err)
	}
	if len(bots.Items) == 0 {
		return nil, nil
	}
	pods, err := h.Pods.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: workload.LabelName + "=" + workload.BotApp,
	})
	if err != nil {
		return nil, fmt.Errorf("list the Bots' Pods of %s: %w", namespace, err)
	}
	podOf := make(map[string]*corev1.Pod, len(pods.Items))
	for i := range pods.Items {
		pod := &pods.Items[i]
		owner := metav1.GetControllerOf(pod)
		if owner != nil && owner.Kind == "StatefulSet" && owner.Name == pod.Spec.ServiceAccountName {
			podOf[owner.Name] = pod
		}
	}
	hosts := make([]workspaceaccess.Host, 0, len(bots.Items))
	for i := range bots.Items {
		bot := &bots.Items[i]
		if bot.DeletionTimestamp != nil || (h.Record != nil && !declaration.OfRecord(bot, h.Record())) {
			continue
		}
		hosts = append(hosts, hostOf(bot, podOf[bot.Name]))
	}
	return hosts, nil
}

// hostOf is bot with pod, its Pod, nil where there is none.
func hostOf(bot *botv1.Bot, pod *corev1.Pod) workspaceaccess.Host {
	host := workspaceaccess.Host{
		Bot: workspaceaccess.Bot{Namespace: bot.Namespace, Name: bot.Name}, UID: string(bot.UID), Generation: bot.Generation,
		Paused: bot.Spec.Paused(),
	}
	if held := apimeta.FindStatusCondition(bot.Status.Conditions, botv1.ConditionAvailable); held != nil {
		host.Held = held.Reason
	}
	if pod == nil {
		return host
	}
	host.Exists, host.PodUID, host.Reports = true, string(pod.UID), givenHosting(pod)
	for i := range pod.Status.ContainerStatuses {
		status := &pod.Status.ContainerStatuses[i]
		if status.Name != RuntimeContainer {
			continue
		}
		switch last := termination.Last(status); {
		case pod.DeletionTimestamp != nil:
			host.Ended = workspaceaccess.Ended{Reason: "Stopped", Message: "The bot's process is ending."}
		case status.State.Running != nil:
			host.Container = status.ContainerID
		case last != nil:
			host.Ended = endedOf(last)
		}
	}
	return host
}

// givenHosting is whether the manager projected a credential of interface 9 into pod (HOST-2).
func givenHosting(pod *corev1.Pod) bool {
	return slices.ContainsFunc(pod.Spec.Volumes, func(v corev1.Volume) bool {
		return v.Projected != nil && slices.ContainsFunc(v.Projected.Sources, func(s corev1.VolumeProjection) bool {
			return s.ServiceAccountToken != nil && s.ServiceAccountToken.Audience == hosting.ClusterAudience
		})
	})
}

// endedOf is why the runtime ended, as a reason STA-2 names: BotInvalid as its termination message says,
// Stopped where it ended without a failure, and Failed for any other.
func endedOf(last *corev1.ContainerStateTerminated) workspaceaccess.Ended {
	reason, message := termination.Reason(last)
	switch {
	case reason == "BotInvalid":
	case last.ExitCode == 0:
		reason, message = "Stopped", "The bot's process ended."
	default:
		reason = termination.Failed
	}
	return workspaceaccess.Ended{Reason: reason, Message: message}
}

// WriteAvailable patches the Bot of uid where its Available condition differs from want, and reads it live
// only where the cached one does, since every pass asks this of every Bot.
func (h Hosts) WriteAvailable(ctx context.Context, bot workspaceaccess.Bot, uid string, want *workspaceaccess.Available) error {
	key := client.ObjectKey{Namespace: bot.Namespace, Name: bot.Name}
	var cached, held botv1.Bot
	if err := h.Reader.Get(ctx, key, &cached); err == nil && string(cached.UID) == uid {
		if _, changed := withAvailable(cached.Status.Conditions, want); !changed {
			return nil
		}
	}
	err := h.Status.Get(ctx, key, &held)
	switch {
	case apierrors.IsNotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("read the Bot %s: %w", bot, err)
	case string(held.UID) != uid:
		return nil
	}
	conditions, changed := withAvailable(held.Status.Conditions, want)
	if !changed {
		return nil
	}
	// The list is one value of a merge patch, so the others' conditions ride with it, and the patch holds
	// the version they were read at: a write between the two is a conflict the next pass takes again.
	raw, err := json.Marshal(map[string]any{
		metadataKey: map[string]any{uidKey: uid, "resourceVersion": held.ResourceVersion},
		statusKey:   map[string]any{"conditions": conditions},
	})
	if err != nil {
		return fmt.Errorf("encode the Bot's conditions: %w", err)
	}
	if err := h.Status.Status().Patch(ctx, &held, client.RawPatch(types.MergePatchType, raw)); err != nil {
		return fmt.Errorf("write the availability of the Bot %s: %w", bot, err)
	}
	return nil
}

// withAvailable answers conditions with want as the Available one, or without one where want is nil, and
// whether that changed them.
func withAvailable(held []metav1.Condition, want *workspaceaccess.Available) ([]metav1.Condition, bool) {
	conditions := slices.Clone(held)
	if want == nil {
		return conditions, apimeta.RemoveStatusCondition(&conditions, botv1.ConditionAvailable)
	}
	status := metav1.ConditionFalse
	if want.True() {
		status = metav1.ConditionTrue
	}
	changed := apimeta.SetStatusCondition(&conditions, metav1.Condition{
		Type: botv1.ConditionAvailable, Status: status, Reason: want.Reason, Message: want.Message,
		ObservedGeneration: want.Generation,
	})
	return conditions, changed
}
