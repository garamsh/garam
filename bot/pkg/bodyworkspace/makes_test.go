package bodyworkspace_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

func TestMakesAnswersByTheCheckThatRefusesABodyAndMakesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		answer     error
		unanswered bool
	}{
		"no policy":                 {},
		"a missing right":           {answer: apierrors.NewForbidden(corev1.Resource("pods"), "engines-probe", errors.New("no right"))},
		"an API server that is off": {answer: errors.New("connection refused"), unanswered: true},
		"an API server that fails":  {answer: apierrors.NewInternalError(errors.New("boom")), unanswered: true},
		"an API server that is busy": {
			answer: apierrors.NewTooManyRequests("later", 1), unanswered: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := newCluster(t)
			found := c.probe
			c.probe = tc.answer

			makes, err := c.Makes(t.Context(), c.body)
			assert.False(t, makes)
			assert.Equal(t, tc.unanswered, err != nil, "error: %v", err)

			// The control: the same body under the policy is one the place makes.
			c.probe = found
			makes, err = c.Makes(t.Context(), c.body)
			require.NoError(t, err)
			assert.True(t, makes)
			assert.Nil(t, c.pod(t, "engines-probe"))
			assert.Empty(t, c.policies(t), "nothing of a body is made")
		})
	}
}
