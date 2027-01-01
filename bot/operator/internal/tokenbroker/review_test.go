package tokenbroker_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authenticationv1 "k8s.io/api/authentication/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kubefake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
)

// reviewing is an API server whose TokenReview answers status for gatewayToken and nothing for any other.
func reviewing(status authenticationv1.TokenReviewStatus, err error) *kubefake.Clientset {
	kube := kubefake.NewClientset()
	kube.PrependReactor("create", "tokenreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		if err != nil {
			return true, nil, err
		}
		review := action.(k8stesting.CreateAction).GetObject().(*authenticationv1.TokenReview)
		if review.Spec.Token != gatewayToken || len(review.Spec.Audiences) != 1 {
			return true, &authenticationv1.TokenReview{}, nil
		}
		return true, &authenticationv1.TokenReview{Spec: review.Spec, Status: status}, nil
	})
	return kube
}

func TestKubeReviewer_AnswersTheUserOnlyForATokenAuthenticatedForTheAudience(t *testing.T) {
	authenticated := authenticationv1.TokenReviewStatus{Authenticated: true,
		Audiences: []string{tokenbroker.DefaultAudience}, User: authenticationv1.UserInfo{Username: gatewayUser,
			Extra: map[string]authenticationv1.ExtraValue{"authentication.kubernetes.io/pod-uid": {gatewayPod},
				"authentication.kubernetes.io/node-name": {gatewayNode}}}}
	caller, ok, err := tokenbroker.KubeReviewer{Kube: reviewing(authenticated, nil)}.Review(context.Background(), gatewayToken, tokenbroker.DefaultAudience)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, tokenbroker.Caller{User: gatewayUser, Pod: gatewayPod, Node: gatewayNode}, caller)

	unbound := authenticated
	unbound.User.Extra = nil
	caller, ok, err = tokenbroker.KubeReviewer{Kube: reviewing(unbound, nil)}.Review(context.Background(), gatewayToken, tokenbroker.DefaultAudience)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, tokenbroker.Caller{User: gatewayUser}, caller, "a token bound to no Pod names none")

	for name, status := range map[string]authenticationv1.TokenReviewStatus{
		"not authenticated":  {Audiences: []string{tokenbroker.DefaultAudience}, User: authenticated.User},
		"another audience":   {Authenticated: true, Audiences: []string{"https://kubernetes.default.svc"}, User: authenticated.User},
		"an error beside it": {Authenticated: true, Audiences: authenticated.Audiences, User: authenticated.User, Error: "expired"},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, err := tokenbroker.KubeReviewer{Kube: reviewing(status, nil)}.Review(context.Background(), gatewayToken, tokenbroker.DefaultAudience)
			require.NoError(t, err)
			assert.False(t, ok)
		})
	}
	_, _, err = tokenbroker.KubeReviewer{Kube: reviewing(authenticated, errors.New("down"))}.Review(context.Background(), gatewayToken, tokenbroker.DefaultAudience)
	assert.Error(t, err, "a review that fails is an error, not a refusal")
}
