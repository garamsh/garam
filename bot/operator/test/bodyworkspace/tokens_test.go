package bodyworkspace_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	access "github.com/garamsh/garam/bot/api/workspace-access/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bodytoken"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/bodyworkspace"
)

const nodeConnection = "node-api"

// noTools is a Bot with no tool now and no way open.
type noTools struct{ workspaceaccess.ToolIssuer }

func (noTools) Tool(
	context.Context, workspaceaccess.Bot, string, string, string,
) (workspaceaccess.PlaceTool, bool, error) {
	return workspaceaccess.PlaceTool{}, false, nil
}

func (noTools) AtWay(string) bool { return false }

func (noTools) OpenWayToken(context.Context, workspaceaccess.Bot, string, string) (access.Token, error) {
	return access.Token{}, bodytoken.ErrNoWay
}

// TestTheComputersTokenIsTheBodysOwnAndEndsWithItsPod takes the token the connector makes with its own rights,
// under the policy, to the API server's review, as the node API does.
func TestTheComputersTokenIsTheBodysOwnAndEndsWithItsPod(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	pods := p.admin.CoreV1().Pods(p.bodies)
	pod, err := pods.Get(t.Context(), string(workspace), metav1.GetOptions{})
	require.NoError(t, err)
	tokens, err := bodytoken.New(bodytoken.Config{
		Kube: p.connector, Namespace: p.bodies, ComputerNamespace: p.sandboxes, Audience: audience, Place: "bodies",
		Workspace: func(_ context.Context, namespace, name string) (tokenbroker.Workspace, bool, error) {
			return tokenbroker.Workspace{BotName: "mira", BotUID: "mira-uid"}, namespace == p.sandboxes && name == pod.Name, nil
		},
		Bot:   func(_, _ string) (tokenbroker.Bot, bool) { return tokenbroker.Bot{UID: "mira-uid"}, true },
		Tools: noTools{}, Issuer: noTools{}, Ways: noTools{},
	})
	require.NoError(t, err)
	ask := func(of *corev1.Pod, container, connection string) (string, error) {
		grant, err := tokens.Grant(t.Context(), tokenbroker.Box{
			PodUID: string(of.UID), Container: container, Namespace: of.Namespace, Pod: of.Name}, connection)
		if err != nil {
			return "", err
		}
		token, life, err := grant.Issue(t.Context())
		if err == nil {
			assert.InDelta(t, 600, life.Seconds(), 30)
		}
		return token, err
	}
	review := func(token, audience string) authenticationv1.TokenReviewStatus {
		t.Helper()
		answer, err := p.admin.AuthenticationV1().TokenReviews().Create(t.Context(), &authenticationv1.TokenReview{
			Spec: authenticationv1.TokenReviewSpec{Token: token, Audiences: []string{audience}}}, metav1.CreateOptions{})
		require.NoError(t, err)
		return answer.Status
	}

	for _, container := range pod.Spec.Containers {
		token, err := ask(pod, container.Name, nodeConnection)
		if container.Name != "adapter" && container.Name != "computer" {
			require.ErrorIs(t, err, tokenbroker.ErrNotGranted, container.Name)
			continue
		}
		require.NoError(t, err, container.Name)
		taken := review(token, audience)
		assert.True(t, taken.Authenticated, taken.Error)
		assert.Equal(t, "system:serviceaccount:"+p.bodies+":"+bodyworkspace.IdentityOf(workspace), taken.User.Username)
		assert.False(t, review(token, "another").Authenticated, "the node API alone takes it")
	}
	_, err = ask(pod, "tools-0", "tool")
	require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "the Bot has no such tool now")

	last, err := ask(pod, "computer", nodeConnection)
	require.NoError(t, err)
	require.NoError(t, pods.Delete(t.Context(), pod.Name, metav1.DeleteOptions{}))
	p.body(t)
	again, err := pods.Get(t.Context(), pod.Name, metav1.GetOptions{})
	require.NoError(t, err)
	require.NotEqual(t, pod.UID, again.UID)

	_, err = ask(pod, "computer", nodeConnection)
	require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "the Pod was made again under its name")
	_, err = ask(again, "computer", nodeConnection)
	require.NoError(t, err, "the control: the Pod that is there")
	require.Eventually(t, func() bool { return !review(last, audience).Authenticated }, takesHold, 250*time.Millisecond,
		"the token of the Pod that is gone")
}
