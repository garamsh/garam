// Package termination reads why a Bot's runtime container ended, from the termination message garam-bot
// writes (garam-bot runtime.md §The status contract). The manager and the connector both write a Bot's
// conditions from it. It imports no domain.
package termination

import (
	"regexp"
	"strings"

	corev1 "k8s.io/api/core/v1"
)

// Failed is the reason of a termination whose message names none.
const Failed = "Failed"

// conditionReason is the form the API server accepts for a condition's reason.
var conditionReason = regexp.MustCompile(`^[A-Za-z]([A-Za-z0-9_,:]*[A-Za-z0-9_])?$`)

// Last is the container's termination now, or else its last one, and nil where it has not ended.
func Last(container *corev1.ContainerStatus) *corev1.ContainerStateTerminated {
	if container.State.Terminated != nil {
		return container.State.Terminated
	}
	return container.LastTerminationState.Terminated
}

// Reason reads the runtime's termination message, `<Reason>: <message>`. A message in another form is
// reported whole under Failed.
func Reason(terminated *corev1.ContainerStateTerminated) (reason, message string) {
	named, rest, found := strings.Cut(strings.TrimSpace(terminated.Message), ": ")
	if found && conditionReason.MatchString(named) {
		return named, rest
	}
	if terminated.Message == "" {
		return Failed, "The runtime exited " + terminated.Reason + " with no termination message."
	}
	return Failed, strings.TrimSpace(terminated.Message)
}
