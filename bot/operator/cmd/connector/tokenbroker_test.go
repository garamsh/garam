package main

import (
	"context"
	"flag"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"

	botv1 "github.com/garamsh/garam/bot/api/declaration/v1alpha1"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	botkube "github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
	"github.com/garamsh/garam/bot/operator/internal/declaration"
	"github.com/garamsh/garam/bot/operator/internal/enginechange"
	"github.com/garamsh/garam/bot/operator/internal/machinetoken"
	servingkube "github.com/garamsh/garam/bot/operator/internal/replicaserving/kube"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

// The Bot and agent-sandbox namespace the connector's token broker tests name.
const (
	brokerBot              = "mira"
	brokerBotUID           = "mira-uid"
	brokerSandboxNamespace = "garam-sandboxes"
	brokerBotNamespace     = "team-a"
	hubAudience            = "https://hub.example"
	wikiService            = "wiki"
	workspaceAudience      = "garam-workspace"
	repoRead               = "repo.read"
	nodeAudience           = "sandbox-node-api"
	testRuntimeClass       = "test-runtime-class"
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

func TestWorkloadProof_IsTheProjectedTokenByDefaultAndOneOfTheTwoWays(t *testing.T) {
	got, err := workloadProof(options{workloadProof: workloadProofSPIFFE, workloadProofFile: "/run/svid/token"})
	require.NoError(t, err)
	assert.Equal(t, machinetoken.SPIFFEProof("/run/svid/token"), got)

	got, err = workloadProof(options{})
	require.NoError(t, err)
	assert.Equal(t, machinetoken.KubernetesProof(defaultWorkloadProofFile), got)

	_, err = workloadProof(options{workloadProof: "oidc", workloadProofFile: "f"})
	assert.Error(t, err)
}

func TestServicesOf_GoToTheHostOfTheServerGaramDeclared(t *testing.T) {
	got := servicesOf([]botv1.ServicePermission{
		{Name: "codehub", Server: "https://hub.example/git", Audience: hubAudience, Scope: []string{repoRead}},
		{Name: wikiService, Server: "https://wiki.example:8443", Audience: wikiService},
		{Name: "broken", Server: "https://wiki.example/%zz", Audience: wikiService, Scope: []string{"read"}},
	})

	assert.Equal(t, map[string]tokenbroker.Service{
		"codehub":   {Audience: hubAudience, Scope: []string{repoRead}, Hosts: []string{"hub.example"}},
		wikiService: {Audience: wikiService, Hosts: []string{"wiki.example:8443"}},
		"broken":    {Audience: wikiService, Scope: []string{"read"}},
	}, got)
}

// declaresCodehub is a declarations domain whose applied Bots each declare codehub.
type declaresCodehub struct{ declaration.Service }

func (declaresCodehub) Bot(string, string) (declaration.AppliedBot, bool) {
	return declaration.AppliedBot{DeclarationID: brokerDeclaration, UID: brokerBotUID, Services: []botv1.ServicePermission{
		{Name: botv1.ServiceCodehub, Server: hubAudience, Audience: hubAudience, Scope: []string{repoRead}},
	}}, true
}

func TestBrokerBots_HaveTheServicesTheirDeclarationNames(t *testing.T) {
	got, ok := brokerBots(declaresCodehub{}, clusterRecord)(brokerBotNamespace, brokerBot)

	require.True(t, ok)
	assert.Equal(t, tokenbroker.Bot{
		DeclarationID: brokerDeclaration, GRN: "grn:acme/iam/bot/b-1", UID: brokerBotUID,
		Services: map[string]tokenbroker.Service{
			botv1.ServiceCodehub: {Audience: hubAudience, Scope: []string{repoRead}, Hosts: []string{"hub.example"}},
		},
	}, got)

	_, ok = brokerBots(appliedOnly{}, clusterRecord)(brokerBotNamespace, "own")
	assert.False(t, ok, "a Bot this record did not apply")
}

// issuerKeys answers the API server's issuer, or its error.
type issuerKeys struct {
	url string
	err error
}

func (k issuerKeys) Keys(context.Context) (bottoken.Issuer, error) {
	return bottoken.Issuer{URL: k.url}, k.err
}

func TestOwnAudiences_AreThePlacesAndTheAPIServersIssuerAndAreNotGuessed(t *testing.T) {
	own := ownAudiences([]string{workspaceAudience}, issuerKeys{url: "https://issuer.example"})
	for audience, want := range map[string]bool{
		workspaceAudience: true, "https://issuer.example": true, hubAudience: false,
	} {
		got, err := own(t.Context(), audience)
		require.NoError(t, err)
		assert.Equal(t, want, got, audience)
	}

	_, err := ownAudiences(nil, issuerKeys{err: assert.AnError})(t.Context(), hubAudience)
	assert.Error(t, err)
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

	got, err = parse("--workload-proof=spiffe", "--workload-proof-file=/run/spiffe/jwt_svid.token")
	require.NoError(t, err)
	assert.Equal(t, workloadProofSPIFFE, got.workloadProof)
	assert.Equal(t, "/run/spiffe/jwt_svid.token", got.workloadProofFile)

	_, err = parse("--workload-proof-file")
	assert.Error(t, err, "a flag with no value")
}

// With bodies off the gateway's copy is left as it was.
func TestToolProxyRoots_AreCopiedOnlyWhereBodiesAreOn(t *testing.T) {
	const proxy, trust, gatewayAt, copied = "tools", "roots", "egress", "release-token-broker"
	client := fake.NewClientset(
		&corev1.ConfigMap{Namespace: proxy, Name: trust, Data: map[string]string{servingkube.TrustKey: "the proxy's"}},
		&corev1.ConfigMap{Namespace: gatewayAt, Name: copied},
	)
	gateway := botkube.GatewayTrust{Namespaces: []string{gatewayAt}, Name: copied}
	o := workspaceOptions{podToolTrust: proxy + "/" + trust}
	data := func() map[string]string {
		held, err := client.CoreV1().ConfigMaps(gatewayAt).Get(t.Context(), copied, metav1.GetOptions{})
		require.NoError(t, err)
		return held.Data
	}
	log := slog.New(slog.DiscardHandler)

	require.NoError(t, copyToolProxyRoots(t.Context(), o, gateway, client, time.Millisecond, log))
	assert.Empty(t, data())

	o.bodies = bodiesOptions{
		namespace: "bodies", adamImage: enginechange.Body, adapterImage: "adapter", routes: "[]", policyHash: "hash",
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- copyToolProxyRoots(ctx, o, gateway, client, time.Millisecond, log) }()
	require.Eventually(t, func() bool { return data()[botkube.ToolProxyRootsKey] == "the proxy's" }, 5*time.Second,
		time.Millisecond)
	cancel()
	require.NoError(t, <-done)
}
