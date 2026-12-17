// Package placebinding is the one rule a place's verifiers read the object a projected ServiceAccount
// token is bound to by: a Pod of the token's ServiceAccount, and nothing else. Interfaces 6 and 7, the
// model gateway's issuers and the tool proxy's issuers read a credential's binding through it.
package placebinding

import "errors"

// Object is the Pod a token is bound to, by its name and UID, in the token's namespace.
type Object struct {
	Name string
	UID  string
}

// ErrUnbound is a token bound to no Pod of its ServiceAccount.
var ErrUnbound = errors.New("it is bound to no Pod of its ServiceAccount")

// Claims is the kubernetes.io claim of a projected ServiceAccount token, which a token's claims are
// read into beside its registered claims.
type Claims struct {
	Kubernetes *Claim `json:"kubernetes.io"`
}

// Claim is what the API server binds a token to. Secret is read only to refuse a token bound to one.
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

// Bound answers the Pod c binds a token of the ServiceAccount namespace/serviceAccount to. A claim of
// another namespace or ServiceAccount, bound to a Secret, to a Pod and a Secret, or to neither, is
// ErrUnbound.
func (c Claims) Bound(namespace, serviceAccount string) (Object, error) {
	held := c.Kubernetes
	if held == nil || held.Namespace != namespace || held.ServiceAccount.Name != serviceAccount ||
		held.Pod == nil || held.Secret != nil || held.Pod.Name == "" || held.Pod.UID == "" {
		return Object{}, ErrUnbound
	}
	return Object{Name: held.Pod.Name, UID: held.Pod.UID}, nil
}
