package placebinding_test

import (
	"errors"
	"testing"

	"github.com/garamsh/garam/bot/pkg/placebinding"
)

func claim(namespace, serviceAccount string, pod, secret *placebinding.Ref) placebinding.Claims {
	held := &placebinding.Claim{Namespace: namespace, Pod: pod, Secret: secret}
	held.ServiceAccount.Name = serviceAccount
	return placebinding.Claims{Kubernetes: held}
}

func TestBound_TakesAPodOfItsServiceAccountAndNothingElse(t *testing.T) {
	pod := &placebinding.Ref{Name: "alpha-0", UID: "pod-uid"}
	secret := &placebinding.Ref{Name: "alpha-machine", UID: "secret-uid"}
	cases := []struct {
		name   string
		claims placebinding.Claims
		want   placebinding.Object
	}{
		{"a Pod", claim("team", "alpha", pod, nil), placebinding.Object{Name: "alpha-0", UID: "pod-uid"}},
		{"a Secret named for the Bot's Machine", claim("team", "alpha", nil, secret), placebinding.Object{}},
		{"a Secret of another name", claim("team", "alpha", nil, &placebinding.Ref{Name: "alpha", UID: "s"}), placebinding.Object{}},
		{"another namespace", claim("other", "alpha", pod, nil), placebinding.Object{}},
		{"another ServiceAccount", claim("team", "beta", pod, nil), placebinding.Object{}},
		{"both", claim("team", "alpha", pod, secret), placebinding.Object{}},
		{"neither", claim("team", "alpha", nil, nil), placebinding.Object{}},
		{"no UID", claim("team", "alpha", &placebinding.Ref{Name: "alpha-0"}, nil), placebinding.Object{}},
		{"no claim", placebinding.Claims{}, placebinding.Object{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.claims.Bound("team", "alpha")
			if c.want == (placebinding.Object{}) {
				if !errors.Is(err, placebinding.ErrUnbound) {
					t.Fatalf("Bound = %v, %v; want ErrUnbound", got, err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("Bound = %v, %v; want %v", got, err, c.want)
			}
		})
	}
}
