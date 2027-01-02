package main

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	kubefake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
	k8stesting "k8s.io/client-go/testing"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/harnesscontext"
	"github.com/garamsh/garam/bot/operator/internal/bottoken"
	"github.com/garamsh/garam/bot/operator/internal/modelprovider"
	"github.com/garamsh/garam/bot/operator/internal/ownaudience"
	servingkube "github.com/garamsh/garam/bot/operator/internal/replicaserving/kube"
	"github.com/garamsh/garam/bot/operator/internal/tokenbroker"
	"github.com/garamsh/garam/bot/operator/internal/toolcatalog"
	"github.com/garamsh/garam/bot/operator/internal/usage"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
	"github.com/garamsh/garam/bot/pkg/sandboxworkspace"
)

const (
	digest = "0000000000000000000000000000000000000000000000000000000000000000"
	// watchedTeam is the release's watched namespace, and workspaces its workspace namespace; namespace
	// is its release namespace.
	namespace   = "garam-system"
	watchedTeam = "game-team"
	workspaces  = "garam-workspaces"
	gatewayURL  = "https://gateway.invalid"
	// toolProxyURL is the Pod workspaces' tool proxy.
	toolProxyURL = "https://tools.invalid"
	// defaultAccount is the ServiceAccount every namespace is given.
	defaultAccount = "default"
	// defaultSize is the memory and the disk of a workspace whose Bot names none.
	defaultSize = "2Gi"
)

func TestAgentImages_TakesEachHarnessOnceAndEachImageByDigest(t *testing.T) {
	images, err := agentImages([]string{"claude-code=registry.invalid/agent@sha256:" + digest})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{harnessClaudeCode: "registry.invalid/agent@sha256:" + digest}, images)

	for _, refused := range [][]string{
		{"registry.invalid/agent@sha256:" + digest},
		{"=registry.invalid/agent@sha256:" + digest},
		{"claude-code=registry.invalid/agent:latest"},
		{"claude-code=registry.invalid/agent@sha256:" + digest[1:]},
		{"claude-code=registry.invalid/a@sha256:" + digest, "claude-code=registry.invalid/b@sha256:" + digest},
	} {
		_, err := agentImages(refused)
		assert.Error(t, err, "%v", refused)
	}
}

func TestEgressRules_ReadsCanonicalPrefixesProtocolsAndPorts(t *testing.T) {
	rules, err := egressRules(" 10.0.0.0/8/tcp/443, 2001:db8::/32/udp/53-54 ,")
	require.NoError(t, err)
	assert.Equal(t, []workspace.EgressRule{
		{
			Prefix: netip.MustParsePrefix("10.0.0.0/8"), Protocol: workspace.ProtocolTCP,
			Ports: []workspace.PortRange{{First: 443, Last: 443}},
		},
		{
			Prefix: netip.MustParsePrefix("2001:db8::/32"), Protocol: workspace.ProtocolUDP,
			Ports: []workspace.PortRange{{First: 53, Last: 54}},
		},
	}, rules)
	none, err := egressRules("")
	require.NoError(t, err)
	assert.Empty(t, none)

	for _, refused := range []string{
		"10.0.0.1/8/tcp/443", // not canonical
		"10.0.0.0/8/icmp/443",
		"10.0.0.0/8/tcp/0",
		"10.0.0.0/8/tcp/65536",
		"10.0.0.0/8/tcp/444-443",
		"10.0.0.0/8/tcp",
		"example.com/32/tcp/443",
	} {
		_, err := egressRules(refused)
		assert.Error(t, err, refused)
	}
}

func TestOriginsOf_NamesTheServicesNamesAtThePortTheServerListensOn(t *testing.T) {
	origins, err := originsOf("garam-connector", namespace, ":8443")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"https://garam-connector.garam-system.svc:8443", "https://garam-connector.garam-system.svc.cluster.local:8443",
	}, origins)

	origins, err = originsOf("garam-connector", namespace, "0.0.0.0:443")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"https://garam-connector.garam-system.svc:443",
		"https://garam-connector.garam-system.svc",
		"https://garam-connector.garam-system.svc.cluster.local:443",
		"https://garam-connector.garam-system.svc.cluster.local",
	}, origins, "the default port is named either way")

	_, err = originsOf("garam-connector", namespace, "8443")
	assert.Error(t, err, "an address with no port")
}

func TestWorkspaceAccess_IsOffWithoutTheNamespaceAndRefusesAPartialConfiguration(t *testing.T) {
	env := workspaceEnv{
		rest:    &rest.Config{Host: "https://kube.invalid"},
		release: workspaceaccess.Release{Namespace: namespace, Name: "garam"}, namespaces: []string{watchedTeam},
		keys: placeStub{}, pods: placeStub{}, bots: placeStub{}, liveBots: placeStub{},
		service: "garam-connector", address: ":8443",
	}
	complete := workspaceOptions{
		namespace: workspaces, helperImage: "registry.invalid/helper@sha256:" + digest,
		podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
		defaultCPU: "1", defaultMemory: defaultSize, defaultDisk: defaultSize,
	}
	// Every namespace has its default ServiceAccount, so a refusal is the option's alone.
	accounts := func() kubernetes.Interface {
		in := []string{workspaces, namespace, watchedTeam}
		all := make([]runtime.Object, 0, len(in))
		for _, in := range in {
			all = append(all, &corev1.ServiceAccount{Namespace: in, Name: defaultAccount})
		}
		return kubefake.NewClientset(all...)
	}

	off, err := workspaceAccess(context.Background(), workspaceOptions{}, env)
	require.NoError(t, err)
	assert.Nil(t, off)
	// Control: the complete configuration is served.
	kube := accounts()
	env.kube = kube
	served, err := workspaceAccess(context.Background(), complete, env)
	require.NoError(t, err)
	assert.NotNil(t, served)
	account, err := kube.CoreV1().ServiceAccounts(workspaces).Get(
		context.Background(), defaultAccount, metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, account.AutomountServiceAccountToken, "the ServiceAccount is changed before a service is served")
	assert.False(t, *account.AutomountServiceAccountToken)
	// Control: the agent-sandbox place beside the Pod place is served too.
	env.kube = accounts()
	served, err = workspaceAccess(context.Background(), withSandboxes(complete), env)
	require.NoError(t, err)
	assert.NotNil(t, served)

	tests := []struct {
		name   string
		change func(*workspaceOptions)
	}{
		{"an option without the namespace", func(o *workspaceOptions) {
			*o = workspaceOptions{given: []string{"--max-dials"}}
		}},
		{"the release namespace", func(o *workspaceOptions) { o.namespace = namespace }},
		{"a watched namespace", func(o *workspaceOptions) { o.namespace = watchedTeam }},
		{"no helper image", func(o *workspaceOptions) { o.helperImage = "" }},
		{"no egress LLM URL", func(o *workspaceOptions) { o.podEgressLLMURL = "" }},
		{"no tool proxy", func(o *workspaceOptions) { o.podToolProxyURL = "" }},
		{"an agent image not by digest", func(o *workspaceOptions) { o.agentImages = stringList{"claude-code=agent"} }},
		{"a harness context that is none of them", func(o *workspaceOptions) { o.harnessContext = "lean" }},
		{"a provider that is none of them", func(o *workspaceOptions) { o.provider = "machine" }},
		{"the agent-sandbox provider without its namespace",
			func(o *workspaceOptions) { o.provider = sandboxworkspace.Name }},
		{"both places and no provider named", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.provider = ""
		}},
		{"a default CPU of none", func(o *workspaceOptions) { o.defaultCPU = "0" }},
		{"a default memory that does not parse", func(o *workspaceOptions) { o.defaultMemory = "much" }},
		{"no default disk", func(o *workspaceOptions) { o.defaultDisk = "" }},
		{"egress that does not parse", func(o *workspaceOptions) { o.podEgress = "anywhere" }},
		{"an agent-sandbox URL without its namespace", func(o *workspaceOptions) { o.sandboxEgressLLMURL = gatewayURL }},
		{"an agent-sandbox flag without its namespace", func(o *workspaceOptions) {
			o.given = []string{"--agent-sandbox-runtime-class"}
		}},
		{"the agent-sandbox namespace is the workspace namespace", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxNamespace = workspaces
		}},
		{"the agent-sandbox namespace is a watched one", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxNamespace = watchedTeam
		}},
		{"agent-sandbox without its model gateway", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxEgressLLMURL = ""
		}},
		{"agent-sandbox without its RuntimeClass", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxRuntimeClass = ""
		}},
		{"agent-sandbox without its tool proxy", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxToolProxyURL = ""
		}},
		{"agent-sandbox with a data volume that is neither claim nor none", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxDataVolume = "volume"
		}},
		{"agent-sandbox with a StorageClass and no claim to hold it", func(o *workspaceOptions) {
			*o = withSandboxes(*o)
			o.sandboxDataVolume, o.sandboxStorageClass = "none", "keeps-files"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := complete
			tt.change(&o)
			env.kube = accounts()
			_, err := workspaceAccess(context.Background(), o, env)
			assert.Error(t, err)
		})
	}
}

func TestPlacesOf_GivesTheAgentSandboxPlaceAloneAModelIssuer(t *testing.T) {
	with := workspaceOptions{
		podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
		sandboxEgressLLMURL: sandboxGatewayURL, sandboxToolProxyURL: sandboxToolsURL,
	}

	providers := modelprovider.Reader{}
	places, err := placesOf(with, workspaceEnv{providers: providers}, nil, nil, sandboxStub{})
	require.NoError(t, err)
	pod := places["pod"]
	assert.Equal(t, gatewayURL, pod.ModelURL)
	assert.Nil(t, pod.Model, "the Pod place's workspaces leave by no egress gateway, so it binds no route (bot ADR 0096)")
	assert.Nil(t, pod.Tools, "no place has a tool issuer before the tool proxy (G6)")
	sandboxes, ok := places[sandboxworkspace.Name]
	require.True(t, ok, "--workspace-provider names the place agent-sandbox")
	assert.Equal(t, sandboxStub{}, sandboxes.Provider)
	assert.Equal(t, sandboxGatewayURL, sandboxes.ModelURL)
	assert.Equal(t, sandboxToolsURL, sandboxes.ToolProxyURL)
	assert.Empty(t, sandboxes.Egress, "its provider refuses every egress rule")
	issuer := modelprovider.Issuer{Providers: providers}
	assert.Equal(t, issuer, sandboxes.Model, "it binds the model providers its Bots name (operator ADR 0120)")
	assert.Equal(t, issuer, sandboxes.Providers, "no service takes the name of a model provider")
	assert.Nil(t, sandboxes.Tools)

	without, err := placesOf(workspaceOptions{podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL},
		workspaceEnv{}, nil, nil, nil)
	require.NoError(t, err)
	assert.NotContains(t, without, sandboxworkspace.Name, "without its provider there is no agent-sandbox place")
}

// Every place tells its workspaces the flag's harness context, and tells them nothing where it is full.
func TestPlacesOf_GivesEveryPlaceTheHarnessContextAndNoneWhereItIsFull(t *testing.T) {
	o := workspaceOptions{
		podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
		sandboxEgressLLMURL: sandboxGatewayURL, sandboxToolProxyURL: sandboxToolsURL,
		harnessContext: harnesscontext.Search,
	}

	searching, err := placesOf(o, workspaceEnv{}, nil, nil, sandboxStub{})
	require.NoError(t, err)
	o.harnessContext = harnesscontext.Full
	full, err := placesOf(o, workspaceEnv{}, nil, nil, sandboxStub{})
	require.NoError(t, err)

	require.Len(t, searching, 2)
	for name, place := range searching {
		assert.Equal(t, harnesscontext.Search, place.HarnessContext, name)
		assert.Empty(t, full[name].HarnessContext, name)
	}
}

// sandboxStub is the agent-sandbox provider, which building the places calls nothing of.
type sandboxStub struct{ workspace.Provider }

// The agent-sandbox place's model gateway and tool proxy.
const (
	sandboxGatewayURL = "https://sandbox-gateway.invalid"
	sandboxToolsURL   = "https://sandbox-tools.invalid"
)

// withSandboxes is o with the agent-sandbox place on, in a namespace of its own.
func withSandboxes(o workspaceOptions) workspaceOptions {
	o.sandboxNamespace, o.sandboxRuntimeClass = "garam-sandboxes", testRuntimeClass
	o.sandboxEgressLLMURL, o.sandboxToolProxyURL = sandboxGatewayURL, sandboxToolsURL
	o.provider = sandboxworkspace.Name
	return o
}

// placeStub is the place's keys, Pods and Bots, which building the service reads none of.
type placeStub struct{}

func (placeStub) Keys(context.Context) (workspaceaccess.Issuer, error) {
	return workspaceaccess.Issuer{}, nil
}
func (placeStub) Pod(context.Context, string, string) (workspaceaccess.Pod, bool, error) {
	return workspaceaccess.Pod{}, false, nil
}
func (placeStub) Marker(context.Context, string, string) (workspaceaccess.Pod, bool, error) {
	return workspaceaccess.Pod{}, false, nil
}
func (placeStub) Served(context.Context, string) (bool, error) { return false, nil }
func (placeStub) Bot(context.Context, workspaceaccess.Bot) (workspaceaccess.Declared, bool, error) {
	return workspaceaccess.Declared{}, false, nil
}
func (placeStub) UID(context.Context, workspaceaccess.Bot) (string, bool, error) {
	return "", false, nil
}

func TestUnmountDefaultToken_StopsTheDefaultServiceAccountMountingItsToken(t *testing.T) {
	ctx := context.Background()
	kube := kubefake.NewClientset(&corev1.ServiceAccount{Namespace: workspaces, Name: defaultAccount})

	require.NoError(t, unmountDefaultToken(ctx, kube, workspaces))

	read, err := kube.CoreV1().ServiceAccounts(workspaces).Get(ctx, defaultAccount, metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, read.AutomountServiceAccountToken)
	assert.False(t, *read.AutomountServiceAccountToken)
	waiting, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	assert.Error(t, unmountDefaultToken(waiting, kube, "elsewhere"), "a default ServiceAccount never made")
}

func TestUnmountDefaultToken_WaitsForTheServiceAccountAndThroughAConflict(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	kube := kubefake.NewClientset()
	conflicts := 1
	kube.PrependReactor("update", "serviceaccounts", func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicts == 0 {
			return false, nil, nil
		}
		conflicts--
		return true, nil, apierrors.NewConflict(corev1.Resource("serviceaccounts"), "default", errors.New("changed"))
	})
	go func() {
		time.Sleep(200 * time.Millisecond)
		_, _ = kube.CoreV1().ServiceAccounts(workspaces).Create(context.Background(),
			&corev1.ServiceAccount{Namespace: workspaces, Name: defaultAccount}, metav1.CreateOptions{})
	}()

	require.NoError(t, unmountDefaultToken(ctx, kube, workspaces))

	read, err := kube.CoreV1().ServiceAccounts(workspaces).Get(ctx, defaultAccount, metav1.GetOptions{})
	require.NoError(t, err)
	require.NotNil(t, read.AutomountServiceAccountToken)
	assert.False(t, *read.AutomountServiceAccountToken)
	assert.Zero(t, conflicts, "the conflict was met")
}

func TestVisit_SeesEveryWorkspaceFlagGivenDefaultsAmongThem(t *testing.T) {
	fs := flag.NewFlagSet(releaseNameConnector, flag.ContinueOnError)
	var o workspaceOptions
	o.register(fs)
	fs.String("garam-url", "", "")
	require.NoError(t, fs.Parse([]string{
		"--max-dials=" + strconv.Itoa(workspaceaccess.DefaultMaxDials),
		"--workspace-audience", workspaceaccess.DefaultAudience, "--workspace-namespace", workspaces,
		"--garam-url", "https://garam.invalid",
	}))

	o.visit(fs)

	assert.ElementsMatch(t, []string{"--max-dials", "--workspace-audience"}, o.given,
		"--workspace-namespace is not counted, and another program's flag is not")
}

func TestPlacesOf_GivesThePodPlaceTheChartsToolProxyAsItsToolIssuerWhereItsFlagsAreSetTogether(t *testing.T) {
	const proxyNamespace, catalogs, uid = "garam-tool-proxy", "garam-tool-credentials", "bot-uid"
	proxy := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(proxy.Close)
	encoded, err := os.ReadFile(rootOf(t, proxy))
	require.NoError(t, err)
	root := string(encoded)
	data, err := toolcatalog.Encode(toolcatalog.Catalog{
		Namespace: watchedTeam, Name: "a", UID: uid,
		Tools: []toolcatalog.Tool{{Name: "deploy", Mode: toolcatalog.ModeFederated, Audience: "deploy.example.com"}},
	})
	require.NoError(t, err)
	env := workspaceEnv{kube: kubefake.NewClientset(
		&corev1.ConfigMap{
			Namespace: proxyNamespace, Name: "garam-tool-proxy-trust", Data: map[string]string{servingkube.TrustKey: root},
		},
		&corev1.ConfigMap{Namespace: catalogs, Name: toolcatalog.Name(uid), Data: data},
	)}
	with := workspaceOptions{
		podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
		sandboxEgressLLMURL: sandboxGatewayURL, sandboxToolProxyURL: sandboxToolsURL,
		toolCredentialFile: "/run/token", podToolIssueURL: "https://garam-tool-proxy.garam-tool-proxy.svc:8444",
		podToolTrust: proxyNamespace + "/garam-tool-proxy-trust", podToolCatalogs: catalogs,
	}
	places, err := placesOf(with, env, nil, nil, sandboxStub{})
	require.NoError(t, err)
	tools := places["pod"].Tools
	require.NotNil(t, tools, "with its four flags, the Pod place's tool issuer is the chart's proxy's")
	trust, err := tools.ToolTrust(context.Background())
	require.NoError(t, err)
	assert.Equal(t, root, trust, "the tools' trust is the roots the proxy publishes")
	held, err := tools.Tools(context.Background(), workspaceaccess.Bot{Namespace: watchedTeam, Name: "a"}, uid)
	require.NoError(t, err)
	assert.Equal(t, []workspaceaccess.PlaceTool{{Name: "deploy", Audience: "deploy.example.com"}}, held,
		"the Bots' tools are read from their catalogs' namespace")
	assert.Nil(t, places[sandboxworkspace.Name].Tools,
		"a tool proxy of the installer's own is sent no credential of the chart's proxy's audience (ADR 0125)")

	same := with
	same.sandboxToolProxyURL = toolProxyURL
	places, err = placesOf(same, env, nil, nil, sandboxStub{})
	require.NoError(t, err)
	assert.Same(t, places["pod"].Tools, places[sandboxworkspace.Name].Tools,
		"where the chart's proxy is the agent-sandbox place's too, one issuer serves both (ADR 0125)")

	for name, change := range map[string]func(*workspaceOptions){
		"no credential":           func(o *workspaceOptions) { o.toolCredentialFile = "" },
		"no issue URL":            func(o *workspaceOptions) { o.podToolIssueURL = "" },
		"no trust":                func(o *workspaceOptions) { o.podToolTrust = "" },
		"no catalogs' namespace":  func(o *workspaceOptions) { o.podToolCatalogs = "" },
		"a trust of no namespace": func(o *workspaceOptions) { o.podToolTrust = "garam-tool-proxy-trust" },
		"a trust of three parts":  func(o *workspaceOptions) { o.podToolTrust = "a/b/c" },
		"an issue URL not https":  func(o *workspaceOptions) { o.podToolIssueURL = "http://garam-tool-proxy:8444" },
	} {
		o := with
		change(&o)
		_, err := placesOf(o, env, nil, nil, sandboxStub{})
		assert.Error(t, err, name)
	}
}

func TestPlaceAudiences_AreTheSharedSetOfInterface7sTheBotTokenServersAndTheAPIServers(t *testing.T) {
	o := workspaceOptions{
		audience: workspaceaccess.DefaultAudience, apiAudiences: stringList{"https://kubernetes.default.svc", "api"},
	}
	audiences := placeAudiences(o, workspaceEnv{botTokenAudience: bottoken.DefaultAudience})
	assert.Equal(t, []string{
		workspaceaccess.DefaultAudience, bottoken.DefaultAudience, "garam-tool-proxy", "garam-hosting",
		"https://kubernetes.default.svc", "api",
	}, audiences)
	// The manager reads the same set (ADR 0106), so the two refuse one list.
	assert.Equal(t, ownaudience.Of(workspaceaccess.DefaultAudience, bottoken.DefaultAudience, o.apiAudiences), audiences)
}

func TestServiceAudiences_AreThePlacesGaramsAndEveryOtherEndpointsAndReachTheWorkspaceAccess(t *testing.T) {
	o := options{
		botTokenAudience: bottoken.DefaultAudience, garamAudience: "https://garam.example/api",
		tokenBrokerAudience: tokenbroker.DefaultAudience, usageAudience: usage.DefaultAudience,
		workspaces: workspaceOptions{
			audience: workspaceaccess.DefaultAudience, apiAudiences: stringList{"extra-issuer"},
			sandboxNodeAudience: nodeAudience,
		},
	}

	got := serviceAudiences(o)

	assert.ElementsMatch(t, []string{
		workspaceaccess.DefaultAudience, bottoken.DefaultAudience, "garam-tool-proxy", "garam-hosting", "extra-issuer",
		"https://garam.example/api", tokenbroker.DefaultAudience, usage.DefaultAudience, nodeAudience,
	}, got)
	assert.Equal(t, got, accessConfig(o.workspaces, workspaceEnv{serviceAudiences: got}).ServiceAudiences)

	o.garamAudience, o.workspaces.sandboxNodeAudience = "", ""
	assert.NotContains(t, serviceAudiences(o), "", "garam and the node API off")
}

func TestAnnouncedRuntimeClass_IsTheSandboxPlacesAndNoneWhereThePlaceIsOff(t *testing.T) {
	on := workspaceOptions{sandboxNamespace: "sandboxes", sandboxRuntimeClass: "sandbox-class"}
	assert.Equal(t, "sandbox-class", on.announcedRuntimeClass())
	assert.Empty(t, workspaceOptions{sandboxRuntimeClass: "sandbox-class"}.announcedRuntimeClass(), "the place is off")
}

const (
	egressProxy = "http://10.77.255.1:3128"
	toolProxy   = "https://garam-tool-proxy.tools.svc"
)

func TestPlacesOf_GivesTheAgentSandboxPlaceTheEgressProxyAndTheToolProxysHost(t *testing.T) {
	tests := []struct {
		name, toolURL, proxyURL, host string
		ok                            bool
	}{
		{"a Service on 443", toolProxy, egressProxy, "garam-tool-proxy.tools.svc:443", true},
		{"a named port", "https://garam-tool-proxy.tools.svc:8443", egressProxy,
			"garam-tool-proxy.tools.svc:8443", true},
		{"a proxy of no port", toolProxy, "http://10.77.255.1", "", false},
		{"a proxy with a credential", toolProxy, "http://u:p@10.77.255.1:3128", "", false},
		{"a tool proxy over http", "http://garam-tool-proxy.tools.svc", egressProxy, "", false},
		{"a tool proxy of an upper-case name", "https://Tools.Example", egressProxy, "", false},
		{"a tool proxy of an address", "https://10.0.0.1", egressProxy, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := workspaceOptions{
				podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
				sandboxEgressLLMURL: sandboxGatewayURL, sandboxToolProxyURL: tt.toolURL, sandboxEgressProxyURL: tt.proxyURL,
			}
			places, err := placesOf(o, workspaceEnv{}, nil, nil, sandboxStub{})
			if !tt.ok {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			sandboxes := places[sandboxworkspace.Name]
			assert.Equal(t, tt.proxyURL, sandboxes.GatewayProxyURL)
			assert.Equal(t, []string{tt.host}, sandboxes.GatewayHosts)
			assert.Empty(t, places["pod"].GatewayProxyURL, "the Pod place's workspaces reach the proxy directly")
		})
	}

	places, err := placesOf(workspaceOptions{
		podEgressLLMURL: gatewayURL, podToolProxyURL: toolProxyURL,
		sandboxEgressLLMURL: sandboxGatewayURL, sandboxToolProxyURL: sandboxToolsURL,
	}, workspaceEnv{}, nil, nil, sandboxStub{})
	require.NoError(t, err)
	assert.Empty(t, places[sandboxworkspace.Name].GatewayProxyURL, "without a proxy the place gives none")
	assert.Empty(t, places[sandboxworkspace.Name].GatewayHosts)
}

func TestABodysPlacementIsReadFromItsOptions(t *testing.T) {
	selector, tolerations, err := bodiesOptions{}.placement()
	require.NoError(t, err)
	assert.Nil(t, selector)
	assert.Nil(t, tolerations)

	selector, tolerations, err = bodiesOptions{
		nodeSelector: `{"kubernetes.io/hostname":"node-b"}`,
		tolerations:  `[{"key":"example.com/bot","operator":"Exists","effect":"NoSchedule"}]`,
	}.placement()
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"kubernetes.io/hostname": "node-b"}, selector)
	assert.Equal(t, []corev1.Toleration{{Key: "example.com/bot", Operator: corev1.TolerationOpExists,
		Effect: corev1.TaintEffectNoSchedule}}, tolerations)

	for _, refused := range []string{`[{"efect":"NoSchedule"}]`, `[] []`, `{}`} {
		_, _, err := bodiesOptions{tolerations: refused}.placement()
		assert.ErrorContains(t, err, "--bodies-tolerations", refused)
	}
}
