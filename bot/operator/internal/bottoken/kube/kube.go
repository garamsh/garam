// Package kube is the bot token domain's Keys, Pods and TrustStore over a Kubernetes API server.
package kube

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/go-jose/go-jose/v4"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/certificate"
)

// The API server's ServiceAccount issuer discovery, which every ServiceAccount may read through the
// default system:service-account-issuer-discovery binding.
const (
	discoveryPath = "/.well-known/openid-configuration"
	keysPath      = "/openid/v1/jwks"
)

// Keys reads the API server's ServiceAccount issuer and its keys.
type Keys struct {
	Kube kubernetes.Interface
}

var _ bottoken.Keys = Keys{}

func (k Keys) Keys(ctx context.Context) (bottoken.Issuer, error) {
	rest := k.Kube.Discovery().RESTClient()
	read, err := rest.Get().AbsPath(discoveryPath).DoRaw(ctx)
	if err != nil {
		return bottoken.Issuer{}, fmt.Errorf("read %s: %w", discoveryPath, err)
	}
	var discovery struct {
		Issuer string `json:"issuer"`
	}
	if err := json.Unmarshal(read, &discovery); err != nil || discovery.Issuer == "" {
		return bottoken.Issuer{}, fmt.Errorf("%s names no issuer", discoveryPath)
	}
	read, err = rest.Get().AbsPath(keysPath).DoRaw(ctx)
	if err != nil {
		return bottoken.Issuer{}, fmt.Errorf("read %s: %w", keysPath, err)
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(read, &keys); err != nil {
		return bottoken.Issuer{}, fmt.Errorf("%s is no key set: %w", keysPath, err)
	}
	return bottoken.Issuer{URL: discovery.Issuer, Keys: keys}, nil
}

// Pods reads Pods, and the StatefulSets that control them, from the API server: a credential's Pod is
// read as it is now, not as a cache last saw it.
type Pods struct {
	Kube kubernetes.Interface
}

// RuntimeContainer is the name of the container of a Bot's Pod that runs the bot's process.
const RuntimeContainer = "runtime"

var _ bottoken.Pods = Pods{}

func (p Pods) Pod(ctx context.Context, namespace, name string) (bottoken.Pod, bool, error) {
	pod, err := p.Kube.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return bottoken.Pod{}, false, nil
	case err != nil:
		return bottoken.Pod{}, false, fmt.Errorf("read the Pod %s/%s: %w", namespace, name, err)
	}
	read := bottoken.Pod{
		UID: string(pod.UID), ServiceAccount: pod.Spec.ServiceAccountName, Deleting: pod.DeletionTimestamp != nil,
	}
	read.Container, read.Started, read.Restarts = runtimeContainer(pod)
	owner := metav1.GetControllerOf(pod)
	if owner == nil || owner.APIVersion != "apps/v1" || owner.Kind != "StatefulSet" {
		return read, true, nil
	}
	set, err := p.Kube.AppsV1().StatefulSets(namespace).Get(ctx, owner.Name, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		return read, true, nil
	case err != nil:
		return bottoken.Pod{}, false, fmt.Errorf("read the StatefulSet %s/%s: %w", namespace, owner.Name, err)
	}
	if set.UID != owner.UID {
		return read, true, nil
	}
	if bot := metav1.GetControllerOf(set); bot != nil && bot.APIVersion == botv1.GroupVersion.String() &&
		bot.Kind == "Bot" {
		read.BotUID = string(bot.UID)
	}
	return read, true, nil
}

// runtimeContainer is the containerID of pod's runtime container while it runs, when it started and how
// often it restarted, and empty while it does not run or the Pod is being deleted.
func runtimeContainer(pod *corev1.Pod) (id string, started time.Time, restarts int32) {
	if pod.DeletionTimestamp != nil {
		return "", time.Time{}, 0
	}
	for _, status := range pod.Status.ContainerStatuses {
		if status.Name == RuntimeContainer && status.State.Running != nil {
			return status.ContainerID, status.State.Running.StartedAt.Time, status.RestartCount
		}
	}
	return "", time.Time{}, 0
}

// TrustStore is the ConfigMap Name in Namespace, under Key. The chart creates it empty, and the
// connector may only get and update it, so it never creates one.
type TrustStore struct {
	Kube      kubernetes.Interface
	Namespace string
	Name      string
	Key       string
}

var _ bottoken.TrustStore = TrustStore{}

// ErrAnotherWriter is a Publish refused because the ConfigMap changed between its read and its write.
var ErrAnotherWriter = errors.New("another process wrote the trust bundle after this one read it")

func (t TrustStore) Publish(ctx context.Context, bundle []byte) error {
	configMaps := t.Kube.CoreV1().ConfigMaps(t.Namespace)
	held, err := configMaps.Get(ctx, t.Name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("read the ConfigMap %s/%s: %w", t.Namespace, t.Name, err)
	}
	if held.Data == nil {
		held.Data = map[string]string{}
	}
	held.Data[t.Key] = string(bundle)
	// The update carries the resourceVersion read, so it never writes over another process.
	_, err = configMaps.Update(ctx, held, metav1.UpdateOptions{})
	if apierrors.IsConflict(err) {
		return ErrAnotherWriter
	}
	if err != nil {
		return fmt.Errorf("write the ConfigMap %s/%s: %w", t.Namespace, t.Name, err)
	}
	return nil
}

// Certificates is the Secret Name in Namespace, which holds the serving certificate under tls.crt and its key
// under tls.key (ADR 0124). The chart creates it empty, and the connector may only get and update it, so it
// never creates one.
type Certificates struct {
	Kube      kubernetes.Interface
	Namespace string
	Name      string
}

var _ bottoken.Certificates = Certificates{}

// The Secret's keys, those of a kubernetes.io/tls Secret.
const (
	certificateKey = "tls.crt"
	privateKeyKey  = "tls.key"
)

func (c Certificates) Load(ctx context.Context) (*tls.Certificate, error) {
	held, err := c.Kube.CoreV1().Secrets(c.Namespace).Get(ctx, c.Name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("read the Secret %s/%s: %w", c.Namespace, c.Name, err)
	}
	if len(held.Data[certificateKey]) == 0 && len(held.Data[privateKeyKey]) == 0 {
		return nil, nil
	}
	kept, err := certificate.Decode(held.Data[certificateKey], held.Data[privateKeyKey])
	if err != nil {
		return nil, fmt.Errorf("the Secret %s/%s: %w", c.Namespace, c.Name, err)
	}
	return kept, nil
}

func (c Certificates) Save(ctx context.Context, kept *tls.Certificate) error {
	pemCertificate, pemKey, err := certificate.Encode(kept)
	if err != nil {
		return err
	}
	secrets := c.Kube.CoreV1().Secrets(c.Namespace)
	held, err := secrets.Get(ctx, c.Name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("read the Secret %s/%s: %w", c.Namespace, c.Name, err)
	}
	if held.Data == nil {
		held.Data = map[string][]byte{}
	}
	held.Data[certificateKey], held.Data[privateKeyKey] = pemCertificate, pemKey
	// The update carries the resourceVersion read, so it never writes over another process.
	if _, err := secrets.Update(ctx, held, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("write the Secret %s/%s: %w", c.Namespace, c.Name, err)
	}
	return nil
}

// GatewayTrust is the trust bundle's copy in the namespace of each egress gateway the token broker serves
// (garam root ADR-0344, garam#3131): the ConfigMap Name in each of Namespaces, under the trust ConfigMap's
// key, since a Pod mounts a ConfigMap of its own namespace alone. mvmd's tokenBroker.ca.configMap names it.
// The chart creates each, and the connector may only get and update it there. No Namespaces is no copy.
type GatewayTrust struct {
	Namespaces []string
	Name       string
}

// Check refuses a copy the connector cannot be serving: Namespaces without Name, one without senders, one
// in the release namespace, whose gateway reads the trust ConfigMap itself, and one in a namespace no
// sender is in. senders are the token broker's <namespace>/<name> ServiceAccounts.
func (g GatewayTrust) Check(releaseNamespace string, senders []string) error {
	if len(g.Namespaces) == 0 {
		return nil
	}
	if g.Name == "" {
		return errors.New("--token-broker-ca-namespaces is set without --token-broker-ca-configmap")
	}
	if len(senders) == 0 {
		return errors.New("--token-broker-ca-namespaces is set while --token-broker-senders admits no gateway")
	}
	sendersIn := make([]string, 0, len(senders))
	for _, sender := range senders {
		namespace, _, _ := strings.Cut(sender, "/")
		sendersIn = append(sendersIn, namespace)
	}
	for _, namespace := range g.Namespaces {
		switch {
		case namespace == releaseNamespace:
			return fmt.Errorf("--token-broker-ca-namespaces holds the release namespace %s, whose gateway "+
				"reads the trust ConfigMap itself", namespace)
		case !slices.Contains(sendersIn, namespace):
			return fmt.Errorf("--token-broker-ca-namespaces holds %s, where no --token-broker-senders gateway is",
				namespace)
		}
	}
	return nil
}

// Stores answers trust followed by its copy in each of g's namespaces, under trust's key, so a bundle
// reaches every gateway before the certificate it names is served (interface 6's T-1).
func (g GatewayTrust) Stores(trust TrustStore) bottoken.TrustStores {
	stores := make(bottoken.TrustStores, 1, 1+len(g.Namespaces))
	stores[0] = trust
	for _, namespace := range g.Namespaces {
		stores = append(stores, TrustStore{Kube: trust.Kube, Namespace: namespace, Name: g.Name, Key: trust.Key})
	}
	return stores
}
