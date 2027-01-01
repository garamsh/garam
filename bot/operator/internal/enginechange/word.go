// Package enginechange decides whether a bot's engine may change (bot ADR 0153 decisions 14 to 18). A change to
// or from the body happens between two runs, and no run is done by both engines: the connector gives the manager
// the word for it as it refuses to open a way, once no turn of before can come again, and opens none until a
// process on the other engine calls.
package enginechange

import (
	"strconv"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// Body is the harness that runs on a body of its own.
	Body = "adam"
	// ConditionReady is the condition of a Bot's status by which the connector gives the manager the word. It is
	// between these two programs, and no name of interface 1.
	ConditionReady = "bot.garam.sh/EngineReady"
	// AnnotationEngine is the annotation on the Pod of a bot's process that names the engine it runs on.
	AnnotationEngine = "bot.garam.sh/engine"
	// AnnotationNow is the annotation of a Bot by which an administrator of the cluster has its engine changed
	// without waiting for its runs (bot ADR 0153 decision 20). Its value is the generation of the declaration it
	// is for.
	AnnotationNow = "bot.garam.sh/change-engine-now"

	reasonReady   = "BetweenRuns"
	reasonWaiting = "EndingEngine"
)

// Waits is whether a change from one engine to another waits for the connector's word.
func Waits(from, to string) bool {
	return from != to && (from == Body || to == Body)
}

// Ready is whether conditions hold the word that a bot may change to engine, its declaration standing at
// generation.
func Ready(conditions []metav1.Condition, generation int64, engine string) bool {
	word := meta.FindStatusCondition(conditions, ConditionReady)

	return word != nil && word.Status == metav1.ConditionTrue && word.ObservedGeneration == generation && word.Message == engine
}

// Now is the generation the mark of annotations is for, and 0 where there is none that can be read.
func Now(annotations map[string]string) int64 {
	generation, err := strconv.ParseInt(annotations[AnnotationNow], 10, 64)
	if err != nil {
		return 0
	}

	return generation
}

// Waiting is what conditions say that the end of the engine before waits for, and empty where they say nothing.
func Waiting(conditions []metav1.Condition) string {
	word := meta.FindStatusCondition(conditions, ConditionReady)
	if word == nil || word.Status == metav1.ConditionTrue {
		return ""
	}

	return word.Message
}

// WithWaiting answers conditions with what the end of the engine before waits for, in the place of the word.
func WithWaiting(conditions []metav1.Condition, generation int64, what string) []metav1.Condition {
	next := append([]metav1.Condition(nil), conditions...)
	meta.SetStatusCondition(&next, metav1.Condition{
		Type: ConditionReady, Status: metav1.ConditionFalse, Reason: reasonWaiting, Message: what, ObservedGeneration: generation,
	})

	return next
}

// WithWord answers conditions with the word for engine at generation, and without one where engine is empty.
func WithWord(conditions []metav1.Condition, generation int64, engine string) []metav1.Condition {
	next := append([]metav1.Condition(nil), conditions...)
	if engine == "" {
		meta.RemoveStatusCondition(&next, ConditionReady)
		return next
	}
	meta.SetStatusCondition(&next, metav1.Condition{
		Type: ConditionReady, Status: metav1.ConditionTrue, Reason: reasonReady, Message: engine, ObservedGeneration: generation,
	})

	return next
}
