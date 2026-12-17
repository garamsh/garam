package kube_test

import (
	"context"
	"testing"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"

	"github.com/garamsh/garam/bot/operator/internal/declaration/kube"
)

// The connector reads and writes the cluster's TrustPolicy under the chart's ClusterRole for its access
// (ADR 0116): read reads it and is refused a write, and write creates it, then updates it.
func TestTrustPolicy_ReadsAndWritesUnderTheChartsClusterRoleForItsAccess(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t)
	objectsUnder := func(name string, verbs []string) *kube.Objects {
		require.NoError(t, k8sClient.Create(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: name},
			Rules: []rbacv1.PolicyRule{{APIGroups: []string{"mvmd.garam.sh"}, Resources: []string{"trustpolicies"},
				Verbs: verbs}}}))
		user := name + "-" + account
		require.NoError(t, k8sClient.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: name},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: name},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: ns, Name: user}},
		}))
		impersonated := rest.CopyConfig(cfg)
		impersonated.Impersonate = rest.ImpersonationConfig{UserName: "system:serviceaccount:" + ns + ":" + user}
		objects, err := kube.New(impersonated, []string{ns})
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			_, _, err := objects.TrustPolicy(ctx)
			return err == nil
		}, eventually, tick, "the binding reaches the authorizer")
		return objects
	}
	reader := objectsUnder("trust-read-"+ns, []string{"get", "list", "watch"})
	writer := objectsUnder("trust-write-"+ns, []string{"get", "list", "watch", "create", "update"})
	first := connection.TrustPolicySpec{RequireSignature: true,
		Cosign: connection.CosignTrust{PublicKeys: []string{"-----BEGIN PUBLIC KEY-----\nfirst\n-----END PUBLIC KEY-----\n"}}}
	second := connection.TrustPolicySpec{Notation: connection.NotationTrust{
		Certificates: []string{"-----BEGIN CERTIFICATE-----\nsecond\n-----END CERTIFICATE-----\n"}, Identities: []string{"*"}}}

	_, found, err := reader.TrustPolicy(ctx)
	require.NoError(t, err)
	assert.False(t, found, "control: the cluster holds no TrustPolicy yet")
	assert.True(t, apierrors.IsForbidden(reader.WriteTrustPolicy(ctx, first)),
		"read alone is refused a write")

	require.NoError(t, writer.WriteTrustPolicy(ctx, first), "write creates default")
	got, found, err := reader.TrustPolicy(ctx)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, first, got, "the spec written is the spec read")

	require.NoError(t, writer.WriteTrustPolicy(ctx, second), "write updates default, its whole spec")
	got, _, err = reader.TrustPolicy(ctx)
	require.NoError(t, err)
	assert.Equal(t, second, got)
}
