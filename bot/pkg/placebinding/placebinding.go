// Package placebinding is the one rule a place's verifiers read the object a projected ServiceAccount
// token is bound to by: a Pod of the token's ServiceAccount, or the marker Secret of the Machine of the
// Bot the ServiceAccount is, which the default cluster's manager binds the tokens it writes into a
// Bot's Machine to (garam-bot-operator ADR 0110). Interfaces 6 and 7, the model gateway's issuers and
// the tool proxy's issuers read a credential's binding through it.
package placebinding

import (
	"errors"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// MarkerSuffix ends the name of a Bot's marker Secret, <bot>-machine.
const MarkerSuffix = "-machine"

// Marker is the name of the marker Secret of the Bot bot's Machine.
func Marker(bot string) string { return bot + MarkerSuffix }

// The controller a marker Secret names: the Bot it stands for.
const (
	BotAPIVersion = "bot.garam.sh/v1alpha1"
	BotKind       = "Bot"
)

// Kind is the kind of object a token is bound to.
type Kind string

// The kinds a place takes a token bound to.
const (
	KindPod    Kind = "Pod"
	KindSecret Kind = "Secret"
)

// Object is the object a token is bound to, by its kind, name and UID, in the token's namespace.
type Object struct {
	Kind Kind
	Name string
	UID  string
}

// ErrUnbound is a token bound to no Pod of its ServiceAccount and to no marker Secret of its Bot.
var ErrUnbound = errors.New("it is bound to no Pod of its ServiceAccount and to no marker Secret of its Bot")

// Claims is the kubernetes.io claim of a projected ServiceAccount token, which a token's claims are
// read into beside its registered claims.
type Claims struct {
	Kubernetes *Claim `json:"kubernetes.io"`
}

// Claim is what the API server binds a token to.
type Claim struct {
	Namespace      string `json:"namespace"`
	Pod            *Ref   `json:"pod"`
	Secret         *Ref   `json:"secret"`
	ServiceAccount struct {
		Name string `json:"name"`
	} `json:"serviceaccount"`
}

// Ref names a bound object.
type Ref struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
}

// Bound answers the object c binds a token of the ServiceAccount namespace/serviceAccount to: a Pod, or
// the marker Secret of the Bot of the ServiceAccount's name. A claim of another namespace or
// ServiceAccount, bound to both, to neither, or to a Secret of another name, is ErrUnbound.
func (c Claims) Bound(namespace, serviceAccount string) (Object, error) {
	held := c.Kubernetes
	if held == nil || held.Namespace != namespace || held.ServiceAccount.Name != serviceAccount {
		return Object{}, ErrUnbound
	}
	switch {
	case held.Pod != nil && held.Secret == nil && held.Pod.Name != "" && held.Pod.UID != "":
		return Object{Kind: KindPod, Name: held.Pod.Name, UID: held.Pod.UID}, nil
	case held.Secret != nil && held.Pod == nil && held.Secret.Name == Marker(serviceAccount) && held.Secret.UID != "":
		return Object{Kind: KindSecret, Name: held.Secret.Name, UID: held.Secret.UID}, nil
	}
	return Object{}, ErrUnbound
}

// MarkerHeld is a marker Secret as the API server holds it now.
type MarkerHeld struct {
	Name string
	UID  string
	// Deleting is whether the Secret is being deleted.
	Deleting bool
	// Controller is its controller, nil where it has none.
	Controller *metav1.OwnerReference
}

// HeldOf is the Secret object as a MarkerHeld. Only its metadata is read.
func HeldOf(object metav1.Object) MarkerHeld {
	return MarkerHeld{
		Name: object.GetName(), UID: string(object.GetUID()), Deleting: object.GetDeletionTimestamp() != nil,
		Controller: metav1.GetControllerOfNoCopy(object),
	}
}

// Holder answers the Bot, by its name and UID, the marker Secret h stands for: the Bot that controls
// it, whose marker name h has, while h is not being deleted. It answers false for any other Secret, so a
// token bound to it is refused like one whose Pod is gone. The Bot's name is its ServiceAccount's.
func (h MarkerHeld) Holder() (name, uid string, ok bool) {
	owner := h.Controller
	if h.Deleting || owner == nil || owner.APIVersion != BotAPIVersion || owner.Kind != BotKind ||
		owner.Name == "" || owner.UID == "" || Marker(owner.Name) != h.Name {
		return "", "", false
	}
	return owner.Name, string(owner.UID), true
}
