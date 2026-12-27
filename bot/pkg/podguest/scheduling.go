package podguest

import (
	"slices"

	corev1 "k8s.io/api/core/v1"
)

// WaitsForRoom reports whether the cluster's scheduler found no node for pod (interface 3 LIFE-9). What
// the scheduler says of it names nodes and counts them, so no caller repeats it.
func WaitsForRoom(pod *corev1.Pod) bool {
	return slices.ContainsFunc(pod.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Reason == corev1.PodReasonUnschedulable
	})
}
