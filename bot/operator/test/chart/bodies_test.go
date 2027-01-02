//go:build chart

package chart

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/garamsh/garam/bot/pkg/bodyworkspace"

	"github.com/garamsh/garam/bot/operator/internal/bodyplace"
	"github.com/garamsh/garam/bot/operator/internal/workspaceaccess"
)

const (
	bodiesNamespace  = "garam-bodies"
	policyKind       = "ValidatingAdmissionPolicy"
	egressPolicyKind = "EgressPolicy"
	nodeAudience     = "sandbox-node-api"
)

var (
	adamImage        = "example.com/garam/adam:0123456789ab@sha256:" + strings.Repeat("7", 64)
	bodyAdapterImage = "example.com/garam/bot/body-adapter:0123456789ab@sha256:" + strings.Repeat("8", 64)
)

// bodiesPlaceValues are everything bots on Adam need but the values that turn them on.
var bodiesPlaceValues = append(slices.Clone(sandboxWorkspaceValues),
	"--set=connector.garamURL=https://garam.example",
	"--set=toolProxy.enabled=true",
	"--set=toolProxy.namespace="+proxyNamespace,
	"--set=toolProxy.credentialsNamespace="+credentialsNamespace,
	"--set=toolProxy.ownRanges={10.244.0.0/16}",
	"--set=images.toolProxy=example.com/garam/bot/operator-tool-proxy:0123456789ab@sha256:"+strings.Repeat("6", 64),
	"--set=workspaces.pod.toolProxyURL=",
	"--set=workspaces.agentSandbox.toolProxyURL=",
	"--set=workspaces.agentSandbox.egressProxyURL=http://10.77.255.1:3128",
	"--set=workspaces.agentSandbox.nodeAPI.caConfigMap.name=node-roots",
	"--set=workspaces.agentSandbox.nodeAPI.cidr=10.0.0.0/16",
	`--set-json=connector.tokenBroker.senders=[{"namespace":"gateway","serviceAccount":"gateway","cidr":"10.1.0.0/16"}]`,
	`--set-json=connector.tokenBroker.caNamespaces=["gateway"]`,
)

// routeModels are the models a route lists.
const routeModels = `"models":[{"name":"model-a","windowTokens":200000,"maxAnswerTokens":8000}]`

// bodiesValues turn bots on Adam on, with two model routes.
var bodiesValues = append(slices.Clone(bodiesPlaceValues),
	"--set=images.adam="+adamImage,
	"--set=images.bodyAdapter="+bodyAdapterImage,
	"--set=images.agents.adam=example.com/garam/bot/agent:0123456789ab@sha256:"+strings.Repeat("9", 64),
	"--set=workspaces.agentSandbox.bodies.namespace="+bodiesNamespace,
	`--set-json=workspaces.agentSandbox.bodies.routes=[`+
		`{"modelProvider":"first.provider","secret":"key-first","host":"first.example:443",`+routeModels+`},`+
		`{"modelProvider":"second","secret":"key-second","host":"second.example:8443","basePath":"/api",`+routeModels+`}]`,
)

var sourceLine = regexp.MustCompile(`(?m)^---\n# Source: [^\n]+\n`)

// manifests are the documents of one template as helm renders them, without its comment on each.
func manifests(t *testing.T, file string, args ...string) []string {
	t.Helper()
	out, err := template(t, append(slices.Clone(args), "--show-only", "templates/"+file)...)
	require.NoError(t, err)
	var found []string
	for _, document := range sourceLine.Split(string(out), -1) {
		if document = strings.TrimSpace(document); document != "" {
			found = append(found, document)
		}
	}

	return found
}

func TestChart_RendersNothingForBodiesWhereTheyAreOff(t *testing.T) {
	off, err := template(t, bodiesPlaceValues...)
	require.NoError(t, err)
	objects, err := decode(off)
	require.NoError(t, err)
	for _, object := range objects {
		assert.NotContains(t, []string{policyKind, policyKind + "Binding", egressPolicyKind}, object.GetKind())
		assert.NotContains(t, object.GetName(), "bodies")
		assert.NotEqual(t, bodiesNamespace, object.GetNamespace())
	}
}

func TestChart_RendersTheBodiesPolicyAsRenderPolicyDoes(t *testing.T) {
	release := workspaceaccess.Release{Namespace: releaseNamespace, Name: releaseName}
	// The policy holds each route's Secret to the name of the chart's own EgressPolicy of that route.
	policies := map[string]string{}
	for _, object := range render(t, bodiesValues...) {
		if object.GetKind() == egressPolicyKind {
			policies[object.GetAnnotations()["bot.garam.sh/model-provider"]] = object.GetName()
		}
	}
	require.Len(t, policies, 2)
	text, hash, err := bodyworkspace.RenderPolicy(bodyworkspace.PolicySettings{
		Name:      releaseNamespace + "." + releaseName + "-bodies",
		Connector: "system:serviceaccount:" + releaseNamespace + ":" + releaseName + "-connector",
		Bodies:    bodiesNamespace, Sandboxes: sandboxNamespace,
		Prefix: release.Prefix(), Audience: nodeAudience,
		AdamImage: adamImage, AdapterImage: bodyAdapterImage,
		Routes: map[string]bodyworkspace.Route{
			"first.provider": {Secret: "key-first", EgressPolicy: policies["first.provider"], Host: "first.example:443"},
			"second":         {Secret: "key-second", EgressPolicy: policies["second"], Host: "second.example:8443"},
		},
	})
	require.NoError(t, err)
	policy, binding, found := strings.Cut(text, "\n---\n")
	require.True(t, found)

	got := manifests(t, "bodies-policy.yaml", bodiesValues...)

	assert.Equal(t, []string{strings.TrimSpace(policy), strings.TrimSpace(binding)}, got)
	assert.Contains(t, got[0], "(policy "+hash+")")
}

func TestChart_ClosesTheBodiesNamespaceAndOpensEachModelRouteToItsHostAlone(t *testing.T) {
	objects := render(t, bodiesValues...)

	namespace := named[corev1.Namespace](t, objects, "Namespace", "", bodiesNamespace)
	assert.Equal(t, podSecurityRestricted, namespace.Labels["pod-security.kubernetes.io/enforce"])
	assert.Equal(t, "keep", namespace.Annotations["helm.sh/resource-policy"])

	closed := named[networkingv1.NetworkPolicy](t, objects, "NetworkPolicy", bodiesNamespace, releaseName+"-bodies-closed")
	assert.Empty(t, closed.Spec.PodSelector.MatchLabels)
	assert.Empty(t, closed.Spec.PodSelector.MatchExpressions)
	assert.Equal(t, []networkingv1.PolicyType{"Ingress", "Egress"}, closed.Spec.PolicyTypes)
	assert.Empty(t, closed.Spec.Ingress)
	assert.Empty(t, closed.Spec.Egress)
	assert.Equal(t, "keep", closed.Annotations["helm.sh/resource-policy"], "it lasts as long as the namespace")

	var hosts []any
	for _, object := range objects {
		if object.GetKind() != egressPolicyKind {
			continue
		}
		assert.Equal(t, bodiesNamespace, object.GetNamespace())
		spec, _, err := unstructured.NestedMap(object.Object, "spec")
		require.NoError(t, err)
		require.Len(t, spec, 1, "a route's policy holds hosts alone: no connection and no internet")
		hosts = append(hosts, spec["hosts"].([]any)...)
	}
	assert.ElementsMatch(t, []any{"first.example", "second.example:8443"}, hosts)
}

func TestChart_GrantsTheConnectorOnlyWhatABodyNeeds(t *testing.T) {
	objects := render(t, bodiesValues...)
	rule := func(group string, resources []string, verbs ...string) rbacv1.PolicyRule {
		return rbacv1.PolicyRule{APIGroups: []string{group}, Resources: resources, Verbs: verbs}
	}
	name := releaseName + "-connector-bodies"

	assert.Equal(t, []rbacv1.PolicyRule{
		rule("", []string{resourcePods}, verbGet, verbList, verbCreate, verbDelete),
		rule("", []string{"pods/exec", "serviceaccounts/token"}, verbCreate),
		rule("", []string{"persistentvolumeclaims"}, verbGet, verbCreate, verbDelete),
		rule("", []string{"serviceaccounts"}, verbCreate, verbDelete),
		rule("sandbox.garam.sh", []string{"egresspolicies"}, verbGet, verbList, verbCreate, verbUpdate, verbDelete),
	}, named[rbacv1.Role](t, objects, kindRole, bodiesNamespace, name).Rules)
	assert.Equal(t, []rbacv1.PolicyRule{
		rule(rbacv1.GroupName, []string{"roles", "rolebindings"}, verbGet, verbCreate, verbDelete),
		rule("agents.x-k8s.io", []string{"sandboxes/exec"}, verbCreate),
		rule("agents.x-k8s.io", []string{"sandboxes/files"}, verbGet, verbUpdate),
	}, named[rbacv1.Role](t, objects, kindRole, sandboxNamespace, name).Rules)
	for _, namespace := range []string{bodiesNamespace, sandboxNamespace} {
		binding := named[rbacv1.RoleBinding](t, objects, "RoleBinding", namespace, name)
		assert.Equal(t, name, binding.RoleRef.Name)
		assert.Equal(t, []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: releaseName + "-connector",
			Namespace: releaseNamespace}}, binding.Subjects)
	}
}

// badPath is what the chart says of a basePath it refuses.
const badPath = "is not a path"

func TestChart_RefusesBodiesItCannotRun(t *testing.T) {
	const taken = "is the release namespace"
	route := func(routes string) string { return "--set-json=workspaces.agentSandbox.bodies.routes=[" + routes + "]" }
	const good = `{"modelProvider":"one","secret":"key-one","host":"one.example:443",` + routeModels + `}`
	model := func(fields string) string {
		return route(`{"modelProvider":"one","secret":"key-one","host":"one.example:443","models":[` + fields + `]}`)
	}
	basePath := func(path string) string {
		return route(`{"modelProvider":"one","secret":"key-one","host":"one.example:443","basePath":"` + path + `",` +
			routeModels + `}`)
	}
	namespace := func(name string) string { return "--set=workspaces.agentSandbox.bodies.namespace=" + name }
	// Turning the tool proxy off takes the rules the chart already has about it out of the way.
	const proxyOff = "--set=toolProxy.enabled=false"
	const proxyURL = "--set=workspaces.agentSandbox.toolProxyURL=http://tool-proxy.example"
	const podProxyURL = "--set=workspaces.pod.toolProxyURL=http://tool-proxy.example"
	_, err := template(t, bodiesValues...)
	require.NoError(t, err, "the values each case changes one thing of are accepted")

	for name, test := range map[string]struct {
		set  string
		want string
		also []string
	}{
		"the release's own":   {namespace(releaseNamespace), taken, nil},
		"a watched namespace": {namespace(watched[0]), taken, nil},
		"the workspaces'":     {namespace(workspaceNamespace), taken, nil},
		"the Sandboxes'":      {namespace(sandboxNamespace), taken, nil},
		"the tool proxy's":    {namespace(proxyNamespace), taken, nil},
		"its credentials'":    {namespace(credentialsNamespace), taken, nil},
		"no namespace":        {namespace(""), "bodies.namespace is required", nil},
		"one image":           {"--set=images.adam=", "are set together", nil},
		"an image by tag":     {"--set=images.adam=example.com/adam:1", "images.adam must be", nil},
		"the connector off":   {connectorOffFlag, "with the connector off", []string{proxyOff}},
		"no tool proxy":       {proxyOff, "need the chart's tool proxy", []string{proxyURL, podProxyURL}},
		"no node API": {
			"--set=workspaces.agentSandbox.nodeAPI.caConfigMap.name=",
			"node API", nil},
		"no gateway to hand tokens to": {
			"--set-json=connector.tokenBroker.senders=[]",
			"tokenBroker.senders", nil},
		"no namespace for the gateway's copy": {
			"--set-json=connector.tokenBroker.caNamespaces=[]",
			"set connector.tokenBroker.caNamespaces", nil},
		"no route": {route(""), "names no model route", nil},
		"a route without a host": {
			route(`{"modelProvider":"one","secret":"key-one"}`),
			"needs modelProvider, secret and host", nil},
		"a host without a port": {
			route(`{"modelProvider":"one","secret":"key-one","host":"one.example"}`),
			"is not <host>:<port>", nil},
		"a port past the last": {
			route(`{"modelProvider":"one","secret":"key-one","host":"one.example:65536"}`),
			"is not from 1 to 65535", nil},
		"a Secret's name": {
			route(`{"modelProvider":"one","secret":"Key","host":"one.example:443"}`),
			"is not a DNS label", nil},
		"a basePath that names a host": {basePath("@other.example"), badPath, nil},
		"a basePath with a port":       {basePath(":8443"), badPath, nil},
		"a basePath ending with /":     {basePath("/api/"), badPath, nil},
		"a basePath with ..":           {basePath("/a/../b"), badPath, nil},
		"a basePath with a query":      {basePath("/a?b"), badPath, nil},
		"a basePath with a variable":   {basePath("/$(a)"), badPath, nil},
		"two routes of a provider": {
			route(good + `,{"modelProvider":"one","secret":"key-two","host":"one.example:443"}`),
			"two model routes are of", nil},
		"no model": {
			route(`{"modelProvider":"one","secret":"key-one","host":"one.example:443"}`),
			"lists no model", nil},
		"a model without a name": {
			model(`{"windowTokens":10,"maxAnswerTokens":1}`),
			"a model without a name", nil},
		"a model without a window": {
			model(`{"name":"m","maxAnswerTokens":1}`),
			"needs windowTokens and maxAnswerTokens", nil},
		"an answer as large as the window": {
			model(`{"name":"m","windowTokens":10,"maxAnswerTokens":10}`),
			"needs windowTokens and maxAnswerTokens", nil},
		"a cost limit without prices": {
			route(`{"modelProvider":"one","secret":"key-one","host":"one.example:443","maxTaskMicroUSD":5,` + routeModels + `}`),
			"needs price.input and price.output", nil},
		"no image of the engine moved from": {"--set=images.agents.adam=null", "need images.agents.adam", nil},
		"ModelProviders not read": {"--set=connector.readModelProviders=false",
			"set connector.readModelProviders", nil},
		"two routes of a Secret": {
			route(good + `,{"modelProvider":"two","secret":"key-one","host":"one.example:443"}`),
			"two model routes name", nil},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := template(t, append(slices.Clone(bodiesValues), append(test.also, test.set)...)...)
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestChart_HandsTheConnectorAndTheManagerTheBodiesTheyRead(t *testing.T) {
	objects := render(t, bodiesValues...)
	arguments := func(program string) map[string]string {
		given := map[string]string{}
		deployment := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-"+program)
		for _, argument := range deployment.Spec.Template.Spec.Containers[0].Args {
			name, value, _ := strings.Cut(argument, "=")
			given[name] = value
		}

		return given
	}
	connector := arguments("connector")

	assert.Contains(t, arguments("manager"), "--bodies")
	assert.Equal(t, bodiesNamespace, connector["--bodies-namespace"])
	assert.Equal(t, adamImage, connector["--bodies-adam-image"])
	assert.Equal(t, bodyAdapterImage, connector["--bodies-adapter-image"])
	routes, err := bodyplace.ParseRoutes(connector["--bodies-routes"])
	require.NoError(t, err)
	require.Len(t, routes, 2)
	assert.Equal(t, "/api", routes["second"].BasePath)
	policy := manifests(t, "bodies-policy.yaml", bodiesValues...)
	assert.Contains(t, policy[0], "(policy "+connector["--bodies-policy-hash"]+")")
}

var bodiesPlacement = []string{
	`--set-json=workspaces.agentSandbox.bodies.nodeSelector={"kubernetes.io/hostname":"node-b"}`,
	"--set-json=workspaces.agentSandbox.bodies.tolerations=" +
		`[{"key":"example.com/bot","operator":"Exists","effect":"NoSchedule"}]`,
	"--set=workspaces.agentSandbox.bodies.storageClass=local",
}

func TestChart_RendersTheSameWhereBodiesAreGivenNoPlacement(t *testing.T) {
	without, err := template(t, bodiesValues...)
	require.NoError(t, err)
	empty, err := template(t, append(slices.Clone(bodiesValues),
		"--set-json=workspaces.agentSandbox.bodies.nodeSelector={}",
		"--set-json=workspaces.agentSandbox.bodies.tolerations=[]",
		"--set=workspaces.agentSandbox.bodies.storageClass=")...)
	require.NoError(t, err)

	assert.Equal(t, string(without), string(empty))
	for _, flag := range []string{"--bodies-node-selector", "--bodies-tolerations", "--bodies-storage-class"} {
		assert.NotContains(t, string(without), flag)
	}
}

func TestChart_PutsTheBodiesPlacementOnTheConnectorsBodiesAlone(t *testing.T) {
	without := render(t, bodiesValues...)
	with := render(t, append(slices.Clone(bodiesValues), bodiesPlacement...)...)
	require.Len(t, with, len(without))

	var added []string
	connector := named[appsv1.Deployment](t, with, "Deployment", releaseNamespace, releaseName+"-connector")
	container := &connector.Spec.Template.Spec.Containers[0]
	container.Args = slices.DeleteFunc(container.Args, func(argument string) bool {
		for _, flag := range []string{"--bodies-node-selector=", "--bodies-tolerations=", "--bodies-storage-class="} {
			if strings.HasPrefix(argument, flag) {
				added = append(added, argument)

				return true
			}
		}

		return false
	})
	assert.Equal(t, []string{
		`--bodies-node-selector={"kubernetes.io/hostname":"node-b"}`,
		`--bodies-tolerations=[{"effect":"NoSchedule","key":"example.com/bot","operator":"Exists"}]`,
		"--bodies-storage-class=local",
	}, added)
	// Nothing else differs: the connector without them, and every other object, the policy among them.
	assert.Equal(t, named[appsv1.Deployment](t, without, "Deployment", releaseNamespace, releaseName+"-connector"),
		connector)
	others := func(objects []unstructured.Unstructured) []unstructured.Unstructured {
		return slices.DeleteFunc(slices.Clone(objects), func(object unstructured.Unstructured) bool {
			return object.GetKind() == "Deployment" && object.GetName() == releaseName+"-connector"
		})
	}
	assert.Equal(t, others(without), others(with))
}

func TestChart_RefusesBodiesValuesWithoutTheImages(t *testing.T) {
	_, err := template(t, append(slices.Clone(bodiesPlaceValues),
		"--set=workspaces.agentSandbox.bodies.namespace="+bodiesNamespace)...)

	require.ErrorContains(t, err, "is set without images.adam and images.bodyAdapter")
}
