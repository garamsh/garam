package kube_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
)

// The token broker's ConfigMap in the gateways' namespaces, as the chart creates it empty there.
const gatewayConfigMap = "garam-token-broker"

// gatewayNamespace is the namespace of the gateway the tests' sender runs in.
const gatewayNamespace = "mvmd-gateway"

// The connector's trust bundle reaches the ConfigMap the chart made in each gateway's namespace, under the
// trust key, and follows it when the serving certificate is replaced.
func TestGatewayTrust_CopiesTheBundleToEachGatewaysNamespace(t *testing.T) {
	release, first, second := newNamespace(t), newNamespace(t), newNamespace(t)
	createConfigMap(t, release, "garam-connector-trust")
	for _, namespace := range []string{first, second} {
		createConfigMap(t, namespace, gatewayConfigMap)
	}
	trust := kube.TrustStore{Kube: clientset, Namespace: release, Name: "garam-connector-trust", Key: "ca.crt"}
	stores := kube.GatewayTrust{Namespaces: []string{first, second}, Name: gatewayConfigMap}.Stores(trust)

	require.NoError(t, stores.Publish(t.Context(), []byte("current")))
	assert.Equal(t, "current", readKey(t, release, "garam-connector-trust"))
	for _, namespace := range []string{first, second} {
		assert.Equal(t, "current", readKey(t, namespace, gatewayConfigMap), "the copy in %s", namespace)
	}

	require.NoError(t, stores.Publish(t.Context(), []byte("next and current")))
	for _, namespace := range []string{first, second} {
		assert.Equal(t, "next and current", readKey(t, namespace, gatewayConfigMap),
			"the copy in %s follows the replaced bundle", namespace)
	}
}

// Control: without namespaces the bundle is published to the trust ConfigMap alone.
func TestGatewayTrust_WithoutNamespacesIsTheTrustConfigMapAlone(t *testing.T) {
	trust := kube.TrustStore{Kube: clientset, Namespace: "garam", Name: "garam-connector-trust", Key: "ca.crt"}
	assert.Len(t, kube.GatewayTrust{Name: gatewayConfigMap}.Stores(trust), 1)
}

func TestGatewayTrust_RefusesACopyNoGatewayReads(t *testing.T) {
	senders := []string{gatewayNamespace + "/sluice"}
	for name, test := range map[string]struct {
		trust   kube.GatewayTrust
		senders []string
		want    string
	}{
		"no ConfigMap": {kube.GatewayTrust{Namespaces: []string{gatewayNamespace}}, senders, "--token-broker-ca-configmap"},
		"no senders": {
			kube.GatewayTrust{Namespaces: []string{gatewayNamespace}, Name: gatewayConfigMap}, nil, "admits no gateway",
		},
		"the release namespace": {
			kube.GatewayTrust{Namespaces: []string{"garam"}, Name: gatewayConfigMap}, []string{"garam/sluice"},
			"the release namespace",
		},
		"no sender there": {
			kube.GatewayTrust{Namespaces: []string{"egress"}, Name: gatewayConfigMap}, senders, "no --token-broker-senders",
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorContains(t, test.trust.Check("garam", test.senders), test.want)
		})
	}

	// Control: a sender's namespace, and no namespace at all, are taken.
	assert.NoError(t, kube.GatewayTrust{Namespaces: []string{gatewayNamespace}, Name: gatewayConfigMap}.Check("garam", senders))
	assert.NoError(t, kube.GatewayTrust{}.Check("garam", nil))
}

func createConfigMap(t *testing.T, namespace, name string) {
	t.Helper()
	_, err := clientset.CoreV1().ConfigMaps(namespace).Create(t.Context(),
		&corev1.ConfigMap{Namespace: namespace, Name: name}, metav1.CreateOptions{})
	require.NoError(t, err)
}

func readKey(t *testing.T, namespace, name string) string {
	t.Helper()
	held, err := clientset.CoreV1().ConfigMaps(namespace).Get(t.Context(), name, metav1.GetOptions{})
	require.NoError(t, err)
	return held.Data["ca.crt"]
}
