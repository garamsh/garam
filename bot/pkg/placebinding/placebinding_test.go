package placebinding_test

import (
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/pkg/placebinding"
)

func claim(namespace, serviceAccount string, pod, secret *placebinding.Ref) placebinding.Claims {
	held := &placebinding.Claim{Namespace: namespace, Pod: pod, Secret: secret}
	held.ServiceAccount.Name = serviceAccount
	return placebinding.Claims{Kubernetes: held}
}

func TestBound_TakesAPodOrTheBotsOwnMarkerSecretAndNothingElse(t *testing.T) {
	pod := &placebinding.Ref{Name: "alpha-0", UID: "pod-uid"}
	marker := &placebinding.Ref{Name: "alpha-machine", UID: "secret-uid"}
	cases := []struct {
		name   string
		claims placebinding.Claims
		want   placebinding.Object
	}{
		{"a Pod", claim("team", "alpha", pod, nil),
			placebinding.Object{Kind: placebinding.KindPod, Name: "alpha-0", UID: "pod-uid"}},
		{"the Bot's marker Secret", claim("team", "alpha", nil, marker),
			placebinding.Object{Kind: placebinding.KindSecret, Name: "alpha-machine", UID: "secret-uid"}},
		{"another Bot's marker Secret", claim("team", "alpha", nil, &placebinding.Ref{Name: "beta-machine", UID: "s"}), placebinding.Object{}},
		{"a Secret of another name", claim("team", "alpha", nil, &placebinding.Ref{Name: "alpha", UID: "s"}), placebinding.Object{}},
		{"another namespace", claim("other", "alpha", nil, marker), placebinding.Object{}},
		{"another ServiceAccount", claim("team", "beta", nil, marker), placebinding.Object{}},
		{"both", claim("team", "alpha", pod, marker), placebinding.Object{}},
		{"neither", claim("team", "alpha", nil, nil), placebinding.Object{}},
		{"no UID", claim("team", "alpha", nil, &placebinding.Ref{Name: "alpha-machine"}), placebinding.Object{}},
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

func TestHolder_IsTheLiveBotThatControlsTheMarker(t *testing.T) {
	controller := true
	bot := metav1.OwnerReference{
		APIVersion: placebinding.BotAPIVersion, Kind: placebinding.BotKind, Name: "alpha", UID: "bot-uid",
		Controller: &controller,
	}
	other, notBot, notController := bot, bot, bot
	other.Name = "beta"
	notBot.Kind = "StatefulSet"
	notController.Controller = nil
	deleted := metav1.Now()
	cases := []struct {
		name   string
		secret metav1.ObjectMeta
		ok     bool
	}{
		{"its Bot's", metav1.ObjectMeta{Name: "alpha-machine", OwnerReferences: []metav1.OwnerReference{bot}}, true},
		{"being deleted", metav1.ObjectMeta{Name: "alpha-machine", OwnerReferences: []metav1.OwnerReference{bot},
			DeletionTimestamp: &deleted}, false},
		{"of no controller", metav1.ObjectMeta{Name: "alpha-machine", OwnerReferences: []metav1.OwnerReference{notController}}, false},
		{"another Bot's", metav1.ObjectMeta{Name: "alpha-machine", OwnerReferences: []metav1.OwnerReference{other}}, false},
		{"not a Bot's", metav1.ObjectMeta{Name: "alpha-machine", OwnerReferences: []metav1.OwnerReference{notBot}}, false},
		{"not named for its Bot", metav1.ObjectMeta{Name: "alpha", OwnerReferences: []metav1.OwnerReference{bot}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name, uid, ok := placebinding.HeldOf(&c.secret).Holder()
			if ok != c.ok || (ok && (name != "alpha" || uid != "bot-uid")) {
				t.Fatalf("Holder = %q, %q, %v; want ok %v", name, uid, ok, c.ok)
			}
		})
	}
}
