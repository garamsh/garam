package main

import (
	"context"
	"flag"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	connection "github.com/garamsh/garam/bot/api/cluster-connection/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// The Bot and agent-sandbox namespace the connector's token broker tests name.
const (
	brokerBot              = "mira"
	brokerBotUID           = "mira-uid"
	brokerSandboxNamespace = "garam-sandboxes"
	brokerBotNamespace     = "team-a"
)

// brokerSandbox is a Sandbox of namespace/name whose labels name release and the Bot team-a/mira.
func brokerSandbox(namespace, name string, release workspaceaccess.Release) *unstructured.Unstructured {
	sandbox := &unstructured.Unstructured{}
	sandbox.SetAPIVersion(sandboxResource.GroupVersion().String())
	sandbox.SetKind("Sandbox")
	sandbox.SetNamespace(namespace)
	sandbox.SetName(name)
	sandbox.SetUID(types.UID(name + "-uid"))
	sandbox.SetLabels(map[string]string{
		workspaceaccess.LabelReleaseNamespace: release.Namespace, workspaceaccess.LabelReleaseName: release.Name,
		workspaceaccess.LabelBotNamespace: brokerBotNamespace, workspaceaccess.LabelBotName: brokerBot,
		workspaceaccess.LabelBotUID: brokerBotUID,
	})
	return sandbox
}

func TestBrokerWorkspace_NamesTheBotOfASandboxThisReleaseMadeInTheAgentSandboxNamespace(t *testing.T) {
	release := workspaceaccess.Release{Namespace: offRelease, Name: offReleaseName}
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{sandboxResource: "SandboxList"})
	for _, sandbox := range []*unstructured.Unstructured{
		brokerSandbox(brokerSandboxNamespace, "ws", release),
		brokerSandbox(brokerSandboxNamespace, "theirs", workspaceaccess.Release{Namespace: "other", Name: offReleaseName}),
		brokerSandbox(brokerBotNamespace, "ws", release),
	} {
		_, err := client.Resource(sandboxResource).Namespace(sandbox.GetNamespace()).
			Create(context.Background(), sandbox, metav1.CreateOptions{})
		require.NoError(t, err)
	}
	workspace := brokerWorkspace(client, brokerSandboxNamespace, release)

	got, ok, err := workspace(context.Background(), brokerSandboxNamespace, "ws")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, tokenbroker.Workspace{
		UID: "ws-uid", BotNamespace: brokerBotNamespace, BotName: brokerBot, BotUID: brokerBotUID,
	}, got)

	for name, at := range map[string][2]string{
		"another release's Sandbox":                 {brokerSandboxNamespace, "theirs"},
		"a Sandbox outside the agent-sandbox place": {brokerBotNamespace, "ws"},
		"no such Sandbox":                           {brokerSandboxNamespace, "none"},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, err := workspace(context.Background(), at[0], at[1])
			require.NoError(t, err)
			assert.False(t, ok)
		})
	}
}

func TestBrokerDelegation_ReadsTheServicesAndHowTheWorkloadIsProved(t *testing.T) {
	const services = `{"garam":{"audience":"https://api.garam.example","scope":["pages:read"],` +
		`"hosts":["api.garam.example"],"header":{"name":"Authorization","scheme":"DPoP"}}}`

	got, workload, err := brokerDelegation(options{
		tokenBrokerServices: services, workloadProof: workloadProofSPIFFE, workloadProofFile: "/run/svid/token",
	})

	require.NoError(t, err)
	assert.Equal(t, machinetoken.SPIFFEProof("/run/svid/token"), workload)
	assert.Equal(t, tokenbroker.Service{
		Audience: "https://api.garam.example", Scope: []string{"pages:read"}, Hosts: []string{"api.garam.example"},
		Header: connection.ConnectionTokenHeader{Name: "Authorization", Scheme: "DPoP"},
	}, got["garam"])

	_, workload, err = brokerDelegation(options{workloadProofFile: defaultWorkloadProofFile})
	require.NoError(t, err)
	assert.Equal(t, machinetoken.KubernetesProof(defaultWorkloadProofFile), workload,
		"the projected ServiceAccount token is the default")

	for name, bad := range map[string]options{
		"a proof of neither way":      {workloadProof: "oidc", workloadProofFile: "f"},
		"services that are no object": {tokenBrokerServices: "[]", workloadProofFile: "f"},
		"a field it does not know":    {tokenBrokerServices: `{"a":{"token":"x"}}`, workloadProofFile: "f"},
		"a service without a scope": {
			tokenBrokerServices: `{"a":{"audience":"x","hosts":["h"],"header":{"name":"A"}}}`, workloadProofFile: "f",
		},
	} {
		_, _, err := brokerDelegation(bad)
		assert.Error(t, err, name)
	}
}

func TestRegisterDelegation_TakesTheKubernetesProofAtItsMountByDefault(t *testing.T) {
	parse := func(args ...string) (options, error) {
		var o options
		fs := flag.NewFlagSet("connector", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		o.registerDelegation(fs)
		return o, fs.Parse(args)
	}

	got, err := parse()
	require.NoError(t, err)
	assert.Equal(t, workloadProofKubernetes, got.workloadProof)
	assert.Equal(t, defaultWorkloadProofFile, got.workloadProofFile)
	assert.Empty(t, got.tokenBrokerServices)

	got, err = parse("--workload-proof=spiffe", "--workload-proof-file=/run/spiffe/jwt_svid.token",
		`--token-broker-services={"garam":{}}`)
	require.NoError(t, err)
	assert.Equal(t, workloadProofSPIFFE, got.workloadProof)
	assert.Equal(t, "/run/spiffe/jwt_svid.token", got.workloadProofFile)
	assert.JSONEq(t, `{"garam":{}}`, got.tokenBrokerServices)

	_, err = parse("--workload-proof-file")
	assert.Error(t, err, "a flag with no value")
}
