package bodyworkspace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

func TestAnEndedBodyIsGoneOnceTheAPIServerHoldsItsPodNoMore(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	pods := p.admin.CoreV1().Pods(p.bodies)
	// The Pod is on a node, and no kubelet here says that it has ended.
	require.NoError(t, pods.Bind(t.Context(), &corev1.Binding{
		Namespace: p.bodies, Name: string(workspace), Target: corev1.ObjectReference{Kind: "Node", Name: "node-1"},
	}, metav1.CreateOptions{}))

	for range 2 {
		gone, err := p.Halt(t.Context(), workspace)
		require.NoError(t, err)
		assert.False(t, gone, "a node that does not answer may run it yet")
	}
	now := int64(0)
	require.NoError(t, pods.Delete(t.Context(), string(workspace), metav1.DeleteOptions{GracePeriodSeconds: &now}))
	gone, err := p.Halt(t.Context(), workspace)
	require.NoError(t, err)
	assert.True(t, gone)
}

// The mark that has an engine changed at once is an annotation of the Bot.
func TestABodysIdentityMayWriteNoBot(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	user := "system:serviceaccount:" + p.bodies + ":" + bodyworkspace.IdentityOf(workspace)
	may := func(verb, group, resource, subresource, namespace string) bool {
		t.Helper()
		asked := &authorizationv1.ResourceAttributes{
			Namespace: namespace, Name: string(workspace), Verb: verb, Group: group, Resource: resource,
			Subresource: subresource,
		}
		review, err := p.admin.AuthorizationV1().SubjectAccessReviews().Create(t.Context(),
			&authorizationv1.SubjectAccessReview{
				Spec: authorizationv1.SubjectAccessReviewSpec{User: user, ResourceAttributes: asked},
			}, metav1.CreateOptions{})
		require.NoError(t, err)
		return review.Status.Allowed
	}
	require.True(t, may(verbCreate, sandboxGroup, "sandboxes", "exec", p.sandboxes), "control: it has its computer")
	for _, namespace := range []string{p.bodies, p.sandboxes, "team-a"} {
		for _, verb := range []string{verbCreate, "patch", verbDelete} {
			assert.False(t, may(verb, "bot.garam.sh", "bots", "", namespace), "%s in %s", verb, namespace)
		}
	}
}
