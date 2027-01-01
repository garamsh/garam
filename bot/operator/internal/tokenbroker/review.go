package tokenbroker

import (
	"context"
	"slices"

	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// KubeReviewer reviews a token by the API server's TokenReview, which also refuses a bound token whose
// Pod or ServiceAccount is gone.
type KubeReviewer struct {
	Kube kubernetes.Interface
}

// podUIDExtra is where the API server's review names the uid of the Pod a token is bound to.
const podUIDExtra = "authentication.kubernetes.io/pod-uid"

// Review answers the caller the token authenticates for audience, and false where the API server does not
// authenticate it for that audience.
func (k KubeReviewer) Review(ctx context.Context, token, audience string) (Caller, bool, error) {
	review, err := k.Kube.AuthenticationV1().TokenReviews().Create(ctx, &authenticationv1.TokenReview{
		Spec: authenticationv1.TokenReviewSpec{Token: token, Audiences: []string{audience}},
	}, metav1.CreateOptions{})
	if err != nil {
		return Caller{}, false, err
	}
	s := review.Status
	if !s.Authenticated || s.Error != "" || !slices.Contains(s.Audiences, audience) {
		return Caller{}, false, nil
	}
	caller := Caller{User: s.User.Username}
	if pod := s.User.Extra[podUIDExtra]; len(pod) == 1 {
		caller.Pod = pod[0]
	}
	return caller, true, nil
}
