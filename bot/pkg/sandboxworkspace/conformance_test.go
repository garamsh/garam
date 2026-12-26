//go:build conformance

package sandboxworkspace_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/api/workspace/v1alpha1/conformance"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

// TestConformanceOnACluster runs interface 3's suite against a cluster that runs agent-sandbox and
// mvmd's RuntimeClass, as the namespaced ServiceAccount of testdata/rbac.yaml. The environment names
// the cluster, the RuntimeClass, the two images, pushed by digest, and a ModelProvider of the cluster
// that the suite's secret binding names.
func TestConformanceOnACluster(t *testing.T) {
	kubeconfig := os.Getenv("SANDBOX_WORKSPACE_KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("SANDBOX_WORKSPACE_KUBECONFIG is not set")
	}
	rest, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	require.NoError(t, err)

	provider, err := sandboxworkspace.New(sandboxworkspace.Config{
		Rest:         rest,
		Namespace:    os.Getenv("SANDBOX_WORKSPACE_NAMESPACE"),
		HelperImage:  os.Getenv("SANDBOX_WORKSPACE_HELPER_IMAGE"),
		RuntimeClass: os.Getenv("SANDBOX_WORKSPACE_RUNTIME_CLASS"),
		Nodes:        strings.FieldsFunc(os.Getenv("SANDBOX_WORKSPACE_NODES"), func(r rune) bool { return r == ',' }),
		DataVolume:   sandboxworkspace.DataVolume(os.Getenv("SANDBOX_WORKSPACE_DATA_VOLUME")),
	})
	require.NoError(t, err)

	conformance.Run(t, conformance.Subject{
		Provider:    provider,
		Image:       os.Getenv("SANDBOX_WORKSPACE_CONFORMANCE_IMAGE"),
		Resources:   v1alpha1.Resources{CPU: 1, MemoryBytes: 256 << 20, DiskBytes: 1 << 30},
		Timeout:     3 * time.Minute,
		BoundSecret: os.Getenv("SANDBOX_WORKSPACE_ROUTE"),
		// mvmd's gateway answers a route's key at the route's own placeholder alone (mvmd ADR 0175).
		Placeholder: func(route string) string { return "{sandbox-route:" + route + "}" },
	})
}
