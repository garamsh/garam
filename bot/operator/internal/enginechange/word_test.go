package enginechange_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/operator/internal/enginechange"
)

func TestReady_BelievesAWordOfThisDeclarationAndThisEngineAlone(t *testing.T) {
	other := metav1.Condition{Type: "Running", Status: metav1.ConditionTrue}
	said := enginechange.WithWord([]metav1.Condition{other}, 4, adam)

	assert.True(t, enginechange.Ready(said, 4, adam))
	assert.False(t, enginechange.Ready(said, 5, adam))
	assert.False(t, enginechange.Ready(said, 4, claude))
	assert.False(t, enginechange.Ready(nil, 4, adam), "no condition means not yet")
	assert.Equal(t, adam, said[1].Message, "the engine's name and nothing else")
	said[1].Status = metav1.ConditionFalse
	assert.False(t, enginechange.Ready(said, 4, adam))
	assert.Equal(t, []metav1.Condition{other}, enginechange.WithWord(said, 4, ""))
}

func TestNow_IsAGenerationAndNothingElse(t *testing.T) {
	for raw, want := range map[string]int64{"7": 7, "": 0, "true": 0, "7.0": 0, " 7": 0} {
		assert.Equal(t, want, enginechange.Now(map[string]string{enginechange.AnnotationNow: raw}), raw)
	}
	assert.Zero(t, enginechange.Now(nil))
}
