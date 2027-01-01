// Package enginechange decides whether a bot's engine may change (bot ADR 0153 decisions 14 to 18). A change to
// or from the body happens between two runs, and no run is done by both engines: the connector gives the manager
// the word for it as it refuses to open a way, once no turn of before can come again, and opens none until a
// process on the other engine calls.
package enginechange

import (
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

	reasonReady = "BetweenRuns"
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
