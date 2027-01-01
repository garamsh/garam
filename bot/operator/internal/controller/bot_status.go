package controller

import (
	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/operator/internal/termination"
)

// The reasons of a Bot's Running condition this reconciler writes itself. Where the runtime last
// terminated, the reason is the one its termination message names (garam-bot runtime.md §The status
// contract).
const (
	reasonBotRunning = "Running"
	reasonStarting   = "Starting"
	// reasonWaitingForTrust is a Bot whose connector has published no trust bundle yet, or a Bot of a
	// controller binding whose trust the release has not published, so no Pod is built for it.
	reasonWaitingForTrust = "WaitingForControllerTrust"
)

// setRunning writes bot's Running condition from pod, the Pod of its StatefulSet, nil where there is
// none: True while the runtime's container is ready and the Pod was made with digest, the template's
// botDigest, and False otherwise (interface 1 STA-1). A ready Pod of another digest still runs an
// earlier declaration. generation is that of the declaration the Pod is built from, and note is added to the message.
func setRunning(bot *botv1.Bot, generation int64, pod *corev1.Pod, digest, note string) {
	status, reason, message := metav1.ConditionFalse, reasonStarting, "The runtime has not reported ready yet."
	if container := runtimeStatus(pod); container != nil {
		switch terminated := termination.Last(container); {
		case container.Ready && pod.Annotations[annotationBotDigest] != digest:
			message = "The Pod of this declaration has not replaced the earlier one yet."
		case container.Ready:
			status, reason, message = metav1.ConditionTrue, reasonBotRunning, "The runtime reports the bot running."
		case terminated != nil:
			reason, message = termination.Reason(terminated)
		}
	}
	if bot.Spec.Paused() && status == metav1.ConditionFalse {
		reason, message = botv1.ReasonPaused, "Someone stopped the bot, and nothing runs it until it is started again."
	}
	setBotCondition(bot, generation, status, reason, message+note)
}

// setBotCondition writes bot's Running condition, for the generation its process is built from.
func setBotCondition(bot *botv1.Bot, generation int64, status metav1.ConditionStatus, reason, message string) {
	meta.SetStatusCondition(&bot.Status.Conditions, metav1.Condition{
		Type: botv1.ConditionRunning, Status: status, Reason: reason, Message: message,
		ObservedGeneration: generation,
	})
	bot.Status.ObservedGeneration = generation
}

func runtimeStatus(pod *corev1.Pod) *corev1.ContainerStatus {
	if pod == nil {
		return nil
	}
	for i := range pod.Status.ContainerStatuses {
		if pod.Status.ContainerStatuses[i].Name == botContainerName {
			return &pod.Status.ContainerStatuses[i]
		}
	}
	return nil
}
