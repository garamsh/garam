package bodyworkspace_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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

// run binds the body's Pod to node, as the scheduler does, and waits until the API server's watch cache holds
// that. A delete it answers with the unbound Pod removes the Pod at once
// (kubernetes registry/generic/registry/store.go), which no delete after a node has run it meets.
func (p *place) run(t *testing.T, node string) {
	t.Helper()
	pods := p.admin.CoreV1().Pods(p.bodies)
	require.NoError(t, pods.Bind(t.Context(), &corev1.Binding{
		Name: string(workspace), Target: corev1.ObjectReference{Kind: "Node", Name: node}}, metav1.CreateOptions{}))
	require.Eventually(t, func() bool {
		held, err := pods.Get(t.Context(), string(workspace), metav1.GetOptions{ResourceVersion: "0"})
		return err == nil && held.Spec.NodeName == node
	}, takesHold, 10*time.Millisecond)
}

// gateway is the gateway of node, as the API server's review of its Pod's token names it.
func (p *place) gateway(t *testing.T, node string) tokenbroker.Caller {
	t.Helper()
	const in, account = metav1.NamespaceDefault, "gateway"
	accounts := p.admin.CoreV1().ServiceAccounts(in)
	if _, err := accounts.Create(t.Context(), &corev1.ServiceAccount{Name: account}, metav1.CreateOptions{}); err != nil {
		require.True(t, apierrors.IsAlreadyExists(err), "%v", err)
	}
	pod, err := p.admin.CoreV1().Pods(in).Create(t.Context(), &corev1.Pod{GenerateName: "gateway-", Spec: corev1.PodSpec{
		NodeName: node, ServiceAccountName: account, Containers: []corev1.Container{{Name: "sluice", Image: "sluice"}},
	}}, metav1.CreateOptions{})
	require.NoError(t, err)
	request := &authenticationv1.TokenRequest{}
	request.Spec.Audiences = []string{tokenbroker.DefaultAudience}
	request.Spec.BoundObjectRef = &authenticationv1.BoundObjectReference{
		APIVersion: "v1", Kind: "Pod", Name: pod.Name, UID: pod.UID}
	token, err := accounts.CreateToken(t.Context(), account, request, metav1.CreateOptions{})
	require.NoError(t, err)
	reviewer := tokenbroker.KubeReviewer{Kube: p.admin}
	caller, ok, err := reviewer.Review(t.Context(), token.Status.Token, tokenbroker.DefaultAudience)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, tokenbroker.Caller{
		User: "system:serviceaccount:" + in + ":" + account, Pod: string(pod.UID), Node: node}, caller)

	return caller
}

// TestTheComputersTokenIsTheBodysOwnAndEndsWithItsPod takes the token the connector makes with its own rights,
// under the policy, to the API server's review, as the node API does.
func TestTheComputersTokenIsTheBodysOwnAndEndsWithItsPod(t *testing.T) {
	t.Parallel()
	p := newPlace(t)
	p.body(t)
	gateway := p.gateway(t, "node-1")
	pods := p.admin.CoreV1().Pods(p.bodies)
	p.run(t, "node-1")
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
			PodUID: string(of.UID), Container: container, Namespace: of.Namespace, Pod: of.Name, Node: gateway.Node}, connection)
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
	gateway = p.gateway(t, "node-2")
	_, err = ask(pod, "computer", nodeConnection)
	require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "the gateway of another node")
	gateway = tokenbroker.Caller{}
	_, err = ask(pod, "computer", nodeConnection)
	require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "a gateway whose node is not known")
	gateway = p.gateway(t, "node-1")
	_, err = ask(pod, "tools-0", "tool")
	require.ErrorIs(t, err, tokenbroker.ErrNotGranted, "the Bot has no such tool now")

	last, err := ask(pod, "computer", nodeConnection)
	require.NoError(t, err)
	require.NoError(t, pods.Delete(t.Context(), pod.Name, metav1.DeleteOptions{GracePeriodSeconds: new(int64)}))
	p.body(t)
	p.run(t, "node-1")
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
