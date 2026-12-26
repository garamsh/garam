package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// startedAt is when every running container of these tests started.
var startedAt = time.Unix(1_800_000_000, 0)

func podWith(statuses ...corev1.ContainerStatus) *corev1.Pod {
	return &corev1.Pod{Status: corev1.PodStatus{ContainerStatuses: statuses}}
}

func status(name, id string, running bool) corev1.ContainerStatus {
	s := corev1.ContainerStatus{Name: name, ContainerID: id, RestartCount: 2}
	if running {
		s.State.Running = &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(startedAt)}
	}
	return s
}

// The runtime container's ID is read from the container named runtime alone, while it runs and its Pod is
// not being deleted; any other answer is empty, which pins and drops nothing (CRED-3).
func TestRuntimeContainer(t *testing.T) {
	deleting := podWith(status("runtime", "containerd://one", true))
	now := metav1.Now()
	deleting.DeletionTimestamp = &now

	for name, test := range map[string]struct {
		pod  *corev1.Pod
		want string
	}{
		"running":               {podWith(status("runtime", "containerd://one", true)), "containerd://one"},
		"among others":          {podWith(status("sidecar", "containerd://side", true), status("runtime", "containerd://one", true)), "containerd://one"},
		"waiting":               {podWith(status("runtime", "containerd://one", false)), ""},
		"another container":     {podWith(status("sidecar", "containerd://side", true)), ""},
		"no status yet":         {podWith(), ""},
		"the Pod being deleted": {deleting, ""},
	} {
		t.Run(name, func(t *testing.T) {
			id, started, restarts := runtimeContainer(test.pod)
			assert.Equal(t, test.want, id)
			if test.want != "" {
				assert.Equal(t, startedAt, started)
				assert.EqualValues(t, 2, restarts)
			}
		})
	}
}
