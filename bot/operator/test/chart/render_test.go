//go:build chart

// Package chart checks the connector chart (deploy/charts/garam-connector) against ADR 0091 as ADR
// 0097 and ADR 0098 amend it: what it renders, with the pinned helm, and what an API server makes of
// installing it. `make chart-check` runs it with HELM and KUBEBUILDER_ASSETS set.
package chart

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

// Values and descriptions several tests share.
const (
	// everyWorkspacePod is the selector of every workspace Pod, as a peer describes it.
	everyWorkspacePod = "[{bot.garam.sh/workspace Exists []}]"
	// anyAddressOn443 is an egress rule to any address on 443, as egress describes it.
	anyAddressOn443 = "0.0.0.0/0[] TCP/443"
	// anyIPv6AddressOn443 is an egress rule to any IPv6 address on 443, as egress describes it.
	anyIPv6AddressOn443 = "::/0[] TCP/443"
	// withoutWorkspaces names a refusal case whose values leave the bots' workspaces off.
	withoutWorkspaces = "without the workspaces"
)

// chartDir is the chart, from this package's directory.
var chartDir = filepath.Join("..", "..", "deploy", "charts", "garam-connector")

const (
	leaseKind        = "Lease"
	secretKind       = "Secret"
	configMapKind    = "ConfigMap"
	releaseName      = "garam"
	releaseNamespace = "garam-system"
	claimName        = "garam-connector-claim"
	botTokenPort     = 8443
)

// fullValues is the values file every render starts from: two watched namespaces, images by digest,
// and the connector on.
var fullValues = filepath.Join(chartDir, "ci", "full-values.yaml")

// watched are fullValues's watched namespaces.
var watched = []string{"game-team", "ops-team"}

// digestForm is the image reference ADR 0091 decision 6 requires.
var digestForm = regexp.MustCompile(`^[^@\s]+:[^@\s/]+@sha256:[0-9a-f]{64}$`)

// helm is the pinned helm binary, and KUBEBUILDER_ASSETS envtest's API server; `make chart-check` sets
// both, and the package refuses to run without them rather than skip.
var helm = os.Getenv("HELM")

func TestMain(m *testing.M) {
	for _, name := range []string{"HELM", "KUBEBUILDER_ASSETS"} {
		if os.Getenv(name) == "" {
			fmt.Fprintf(os.Stderr, "%s is not set; run `make chart-check`\n", name)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// template renders the chart as release garam in garam-system from fullValues and extra arguments,
// and returns helm's output and error.
func template(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(helm, append([]string{
		"template", releaseName, chartDir, namespaceFlag, releaseNamespace, "--values", fullValues,
	}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%w: %s", err, stderr.String())
	}
	return out, nil
}

// render renders the chart as template does and decodes what it renders.
func render(t *testing.T, args ...string) []unstructured.Unstructured {
	t.Helper()
	out, err := template(t, args...)
	if err != nil {
		t.Fatalf("helm template: %v", err)
	}
	objects, err := decode(out)
	if err != nil {
		t.Fatal(err)
	}
	return objects
}

func decode(stream []byte) ([]unstructured.Unstructured, error) {
	decoder := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(stream), 4096)
	var objects []unstructured.Unstructured
	for {
		var object map[string]any
		if err := decoder.Decode(&object); errors.Is(err, io.EOF) {
			return objects, nil
		} else if err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
		if object != nil {
			objects = append(objects, unstructured.Unstructured{Object: object})
		}
	}
}

// typed returns the objects of kind, converted to T.
func typed[T any](t *testing.T, objects []unstructured.Unstructured, kind string) []T {
	t.Helper()
	var found []T
	for _, object := range objects {
		if object.GetKind() != kind {
			continue
		}
		var value T
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, &value); err != nil {
			t.Fatalf("%s %s: %v", kind, object.GetName(), err)
		}
		found = append(found, value)
	}
	return found
}

func named[T any](t *testing.T, objects []unstructured.Unstructured, kind, namespace, name string) T {
	t.Helper()
	for _, object := range objects {
		if object.GetKind() == kind && object.GetNamespace() == namespace && object.GetName() == name {
			return typed[T](t, []unstructured.Unstructured{object}, kind)[0]
		}
	}
	t.Fatalf("no %s %s/%s rendered", kind, namespace, name)
	var zero T
	return zero
}

// forbidden names each object that opens an inbound path from outside the cluster, or a right beyond
// named namespaces (ADR 0091 decisions 1 and 4): a ClusterRole or ClusterRoleBinding, a webhook
// configuration, an Ingress, an APIService, and a Service of type LoadBalancer or NodePort or with
// external IPs.
func forbidden(objects []unstructured.Unstructured) []string {
	var found []string
	for _, object := range objects {
		label := object.GetKind() + " " + object.GetName()
		switch object.GetKind() {
		case "ClusterRole", "ClusterRoleBinding", "ValidatingWebhookConfiguration",
			"MutatingWebhookConfiguration", "ValidatingAdmissionPolicy", "ValidatingAdmissionPolicyBinding",
			"Ingress", "IngressClass", "Gateway", "APIService":
			found = append(found, label)
		case "Service":
			kind, _, _ := unstructured.NestedString(object.Object, "spec", "type")
			external, _, _ := unstructured.NestedStringSlice(object.Object, "spec", "externalIPs")
			if kind == string(corev1.ServiceTypeLoadBalancer) || kind == string(corev1.ServiceTypeNodePort) ||
				len(external) > 0 {
				found = append(found, label)
			}
		}
	}
	return found
}

// definitionsRead are the connector's read of the declared kinds' definitions, its ClusterRole and its
// binding, which a render with garam and the connector on holds by default (operator ADR 0121).
var definitionsRead = []string{
	"ClusterRole " + releaseName + "-connector-definitions",
	"ClusterRoleBinding " + releaseName + "-connector-definitions",
}

// runtimeClassRead is the connector's read of the RuntimeClass its agent-sandbox workspaces run on, its
// ClusterRole and its binding, which a render with garam on and the agent-sandbox place on holds
// (operator ADR 0121's reading, cluster-connection REP-16).
var runtimeClassRead = []string{
	"ClusterRole " + releaseName + "-connector-runtime-class",
	"ClusterRoleBinding " + releaseName + "-connector-runtime-class",
}

// modelProvidersRead is the connector's read of the cluster's ModelProviders, its ClusterRole and its
// binding, which a render with garam on and the agent-sandbox place on holds by default (operator ADR 0120).
var modelProvidersRead = []string{
	"ClusterRole " + releaseName + "-connector-model-providers",
	"ClusterRoleBinding " + releaseName + "-connector-model-providers",
}

// beyondDefinitionsRead names what forbidden names in objects other than definitionsRead,
// runtimeClassRead and modelProvidersRead.
func beyondDefinitionsRead(objects []unstructured.Unstructured) []string {
	return slices.DeleteFunc(forbidden(objects), func(found string) bool {
		return slices.Contains(definitionsRead, found) || slices.Contains(runtimeClassRead, found) ||
			slices.Contains(modelProvidersRead, found)
	})
}

func TestForbidden_NamesEachClusterRightAndInboundPath(t *testing.T) {
	objects, err := decode([]byte(`
kind: ClusterRole
metadata: {name: a}
---
kind: ClusterRoleBinding
metadata: {name: b}
---
kind: ValidatingWebhookConfiguration
metadata: {name: c}
---
kind: MutatingWebhookConfiguration
metadata: {name: d}
---
kind: Ingress
metadata: {name: e}
---
kind: APIService
metadata: {name: f}
---
kind: Service
metadata: {name: g}
spec: {type: LoadBalancer}
---
kind: Service
metadata: {name: h}
spec: {type: NodePort}
---
kind: Service
metadata: {name: i}
spec: {externalIPs: [192.0.2.1]}
---
kind: Service
metadata: {name: allowed}
spec: {type: ClusterIP}
---
kind: Role
metadata: {name: allowed}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"ClusterRole a", "ClusterRoleBinding b", "ValidatingWebhookConfiguration c",
		"MutatingWebhookConfiguration d", "Ingress e", "APIService f", "Service g", "Service h", "Service i",
	}
	if got := forbidden(objects); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("forbidden = %q, want %q", got, want)
	}
}

func TestBeyondDefinitionsRead_LeavesOutTheDefinitionsReadAndTheRuntimeClassReadAlone(t *testing.T) {
	objects, err := decode([]byte(`
kind: ClusterRole
metadata: {name: garam-connector-definitions}
---
kind: ClusterRoleBinding
metadata: {name: garam-connector-definitions}
---
kind: ClusterRole
metadata: {name: other-connector-definitions}
---
kind: ClusterRoleBinding
metadata: {name: garam-connector-routes}
---
kind: ClusterRole
metadata: {name: garam-connector-runtime-class}
---
kind: ClusterRoleBinding
metadata: {name: garam-connector-runtime-class}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ClusterRole other-connector-definitions", "ClusterRoleBinding garam-connector-routes"}
	if got := beyondDefinitionsRead(objects); !slices.Equal(got, want) {
		t.Fatalf("beyondDefinitionsRead = %q, want %q", got, want)
	}
}

// valueSets are the renders every invariant is checked on: the full values, the connector off, a
// proxy, metrics on, the bots' workspaces, with the agent-sandbox
// place too, garam off, garam's binding, directly and through a proxy, a controller binding of the
// place's own, the tool proxy, and bots on Adam.
var valueSets = map[string][]string{
	"full":          nil,
	"connector off": {connectorOffFlag},
	"proxy":         {"--set=proxy.url=http://proxy.example:3128", "--set=proxy.cidr=10.9.0.0/24"},
	"metrics": {
		"--set=metrics.enabled=true",
		`--set-json=metrics.from=[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"monitoring"}}}]`,
	},
	"workspaces":               workspaceValues,
	"agent-sandbox workspaces": sandboxWorkspaceValues,
	caseGaramOff:               garamOffValues,
	"garam off workspaces":     append(slices.Clone(garamOffValues), workspaceValues...),
	"garam machine":            machineValues,
	"garam machine proxy":      machineProxyValues,
	"controllers":              controllerValues,
	"tool proxy":               proxyValues,
	"bodies":                   bodiesValues,
}

// bodiesClusterObjects are what bots on Adam add at the cluster's scope: the connector's token review of
// the senders of bodies' tokens, and the admission policy over the bodies' namespace.
var bodiesClusterObjects = []string{
	"ClusterRole " + releaseName + "-connector-token-review",
	"ClusterRoleBinding " + releaseName + "-connector-token-review",
	"ValidatingAdmissionPolicy " + releaseNamespace + "." + releaseName + "-bodies",
	"ValidatingAdmissionPolicyBinding " + releaseNamespace + "." + releaseName + "-bodies",
}

// Every value set renders no cluster right and no inbound path from outside but the definitions read the
// chart renders by default (TestChart_GrantsTheConnectorTheDefinitionsReadAloneByDefault), and, with bots
// on Adam, bodiesClusterObjects.
func TestChart_RendersNoClusterRightButTheDefinitionsReadAndNoInboundPathFromOutside(t *testing.T) {
	for name, args := range valueSets {
		t.Run(name, func(t *testing.T) {
			var want []string
			if name == "bodies" {
				want = bodiesClusterObjects
			}
			found := beyondDefinitionsRead(render(t, args...))
			slices.Sort(found)
			if !slices.Equal(found, want) {
				t.Fatalf("the chart renders %q, want %q", found, want)
			}
		})
	}
}

func TestChart_RendersEachObjectOnce(t *testing.T) {
	for name, args := range valueSets {
		t.Run(name, func(t *testing.T) {
			seen := map[string]bool{}
			for _, object := range render(t, args...) {
				key := object.GetKind() + " " + object.GetNamespace() + "/" + object.GetName()
				if seen[key] {
					t.Errorf("%s rendered twice", key)
				}
				seen[key] = true
			}
		})
	}
}

func TestChart_PinsEveryImageByDigest(t *testing.T) {
	for name, args := range valueSets {
		t.Run(name, func(t *testing.T) {
			for _, deployment := range typed[appsv1.Deployment](t, render(t, args...), "Deployment") {
				for _, container := range deployment.Spec.Template.Spec.Containers {
					images := []string{container.Image}
					for _, arg := range container.Args {
						for _, flag := range []string{"--bot-image=", "--workspace-helper-image="} {
							if image, ok := strings.CutPrefix(arg, flag); ok {
								images = append(images, image)
							}
						}
						if value, ok := strings.CutPrefix(arg, "--agent-image="); ok {
							_, image, _ := strings.Cut(value, "=")
							images = append(images, image)
						}
					}
					for _, image := range images {
						if !digestForm.MatchString(image) {
							t.Errorf("%s/%s runs %q, not pinned by digest", deployment.Name, container.Name, image)
						}
					}
				}
			}
		})
	}
}

func TestChart_RefusesAnImageNotPinnedByDigest(t *testing.T) {
	// The control: fullValues's images, in digest form, render.
	if _, err := template(t); err != nil {
		t.Fatalf("helm template with images by digest: %v", err)
	}
	for _, image := range []string{
		"manager=example.com/garam/bot/operator-manager:0123456789ab",
		"connector=example.com/garam/bot/operator-connector@sha256:" + strings.Repeat("2", 64),
		"runtime=",
	} {
		t.Run(image, func(t *testing.T) {
			_, err := template(t, "--set=images."+image)
			if err == nil || !strings.Contains(err.Error(), "must be <repository>:<tag>@sha256:<digest>") {
				t.Fatalf("helm template = %v, want the digest refusal", err)
			}
		})
	}
}

func TestChart_RunsOneConnectorAndReplacesItWithNoOverlap(t *testing.T) {
	connector := named[appsv1.Deployment](t, render(t), "Deployment", releaseNamespace, releaseName+"-connector")
	if connector.Spec.Replicas == nil || *connector.Spec.Replicas != 1 {
		t.Errorf("replicas = %v, want 1", connector.Spec.Replicas)
	}
	if connector.Spec.Strategy.Type != appsv1.RecreateDeploymentStrategyType {
		t.Errorf("strategy = %q, want Recreate", connector.Spec.Strategy.Type)
	}
}

func TestChart_LeavesTheManagerAloneWhereTheConnectorIsOff(t *testing.T) {
	// garam's URL is unset and its root is not, which a render that still reaches the connector's
	// templates refuses.
	objects := render(t, connectorOffFlag, "--set=connector.garamURL=")
	for _, object := range objects {
		if strings.Contains(object.GetName(), "connector") && object.GetName() != claimName {
			t.Errorf("%s %s/%s rendered with the connector off", object.GetKind(), object.GetNamespace(), object.GetName())
		}
	}
	named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-manager")
	claims := 0
	for _, object := range objects {
		if object.GetKind() == leaseKind {
			claims++
		}
	}
	if claims != len(watched) {
		t.Errorf("%d claims rendered with the connector off, want %d", claims, len(watched))
	}
}

// policy returns the NetworkPolicy selecting a program's Pods, and fails unless it governs both
// directions.
func policy(t *testing.T, objects []unstructured.Unstructured, program string) networkingv1.NetworkPolicy {
	t.Helper()
	var found []networkingv1.NetworkPolicy
	for _, candidate := range typed[networkingv1.NetworkPolicy](t, objects, "NetworkPolicy") {
		if candidate.Spec.PodSelector.MatchLabels["app.kubernetes.io/name"] == program {
			found = append(found, candidate)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d NetworkPolicies select the %s, want 1", len(found), program)
	}
	types := fmt.Sprint(found[0].Spec.PolicyTypes)
	if types != "[Ingress Egress]" {
		t.Fatalf("the %s's NetworkPolicy governs %s, want [Ingress Egress]", program, types)
	}
	return found[0]
}

// egress describes each egress rule as "<peer> <protocol>/<port>,...".
func egress(rules []networkingv1.NetworkPolicyEgressRule) []string {
	described := make([]string, 0, len(rules))
	for _, rule := range rules {
		var peers []string
		for _, peer := range rule.To {
			switch {
			case peer.IPBlock != nil:
				peers = append(peers, peer.IPBlock.CIDR+fmt.Sprint(peer.IPBlock.Except))
			case peer.NamespaceSelector != nil && peer.PodSelector != nil:
				peers = append(peers, fmt.Sprintf("%v/%v", peer.NamespaceSelector.MatchLabels, peer.PodSelector.MatchLabels))
			default:
				peers = append(peers, "unnarrowed peer")
			}
		}
		var ports []string
		for _, port := range rule.Ports {
			ports = append(ports, fmt.Sprintf("%s/%s", *port.Protocol, port.Port.String()))
		}
		described = append(described, strings.Join(peers, "+")+" "+strings.Join(ports, ","))
	}
	return described
}

const (
	dnsEgress = "map[kubernetes.io/metadata.name:kube-system]/map[k8s-app:kube-dns] UDP/53,TCP/53"
	apiEgress = "10.0.0.1/32[] TCP/443"
)

func TestChart_AdmitsNoIngressToTheManagerAndSendsItToTheAPIServerAlone(t *testing.T) {
	manager := policy(t, render(t), "manager")
	if len(manager.Spec.Ingress) != 0 {
		t.Errorf("the manager admits %v, want no ingress", manager.Spec.Ingress)
	}
	if got := egress(manager.Spec.Egress); strings.Join(got, ";") != apiEgress {
		t.Errorf("the manager's egress = %q, want %q", got, apiEgress)
	}
}

func TestChart_AdmitsTheManagersMetricsOnlyFromTheNamedPeersWhereTheyAreOn(t *testing.T) {
	manager := policy(t, render(t, valueSets["metrics"]...), "manager")
	if len(manager.Spec.Ingress) != 1 || len(manager.Spec.Ingress[0].From) != 1 ||
		manager.Spec.Ingress[0].From[0].NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"] != "monitoring" ||
		len(manager.Spec.Ingress[0].Ports) != 1 || manager.Spec.Ingress[0].Ports[0].Port.IntValue() != 8080 {
		t.Errorf("the manager admits %+v, want the monitoring namespace on 8080 alone", manager.Spec.Ingress)
	}
	if _, err := template(t, "--set=metrics.enabled=true"); err == nil ||
		!strings.Contains(err.Error(), "metrics.from is required") {
		t.Errorf("metrics on with no peers = %v, want refused", err)
	}
}

func TestChart_AdmitsTheWatchedNamespacesBotsToTheConnectorsBotTokenPortAlone(t *testing.T) {
	connector := policy(t, render(t), "connector")
	if len(connector.Spec.Ingress) != 1 {
		t.Fatalf("the connector has %d ingress rules, want 1", len(connector.Spec.Ingress))
	}
	rule := connector.Spec.Ingress[0]
	if len(rule.Ports) != 1 || *rule.Ports[0].Protocol != corev1.ProtocolTCP ||
		rule.Ports[0].Port.IntValue() != botTokenPort {
		t.Errorf("the connector admits ports %v, want TCP/%d alone", rule.Ports, botTokenPort)
	}
	if len(rule.From) != 1 {
		t.Fatalf("the connector admits %d peers, want 1", len(rule.From))
	}
	peer := rule.From[0]
	if peer.IPBlock != nil || peer.NamespaceSelector == nil || peer.PodSelector == nil {
		t.Fatalf("the connector admits %+v, want bots' Pods of named namespaces", peer)
	}
	if fmt.Sprint(peer.PodSelector.MatchLabels) != "map[app.kubernetes.io/name:garam-bot]" ||
		len(peer.PodSelector.MatchExpressions) != 0 {
		t.Errorf("the connector admits Pods %v, want the bots' processes", peer.PodSelector)
	}
	namespaces := peer.NamespaceSelector
	if len(namespaces.MatchLabels) != 0 || len(namespaces.MatchExpressions) != 1 ||
		namespaces.MatchExpressions[0].Key != corev1.LabelMetadataName ||
		namespaces.MatchExpressions[0].Operator != "In" ||
		strings.Join(namespaces.MatchExpressions[0].Values, ",") != strings.Join(watched, ",") {
		t.Errorf("the connector admits namespaces %+v, want %v", namespaces, watched)
	}
}

func TestChart_SendsTheConnectorToGaramThroughTheProxyWhereOneIsSet(t *testing.T) {
	for name, test := range map[string]struct {
		args  []string
		garam string
	}{
		"no proxy": {nil, anyAddressOn443},
		"proxy":    {valueSets["proxy"], "10.9.0.0/24[] TCP/3128"},
	} {
		t.Run(name, func(t *testing.T) {
			connector := policy(t, render(t, test.args...), "connector")
			want := []string{test.garam, dnsEgress, apiEgress}
			if got := egress(connector.Spec.Egress); strings.Join(got, ";") != strings.Join(want, ";") {
				t.Errorf("the connector's egress = %q, want %q", got, want)
			}
		})
	}
	if _, err := template(t, "--set=proxy.url=http://proxy.example:3128"); err == nil ||
		!strings.Contains(err.Error(), "proxy.cidr is required") {
		t.Errorf("a proxy with no address range = %v, want refused", err)
	}
}

func TestChart_ClaimsEachWatchedNamespaceForItsRelease(t *testing.T) {
	var claimed []string
	for _, lease := range render(t) {
		if lease.GetKind() != leaseKind {
			continue
		}
		holder, _, _ := unstructured.NestedString(lease.Object, "spec", "holderIdentity")
		if lease.GetName() != claimName || holder != releaseNamespace+"/"+releaseName {
			t.Errorf("Lease %s/%s held by %q, want %s held by %s/%s",
				lease.GetNamespace(), lease.GetName(), holder, claimName, releaseNamespace, releaseName)
		}
		claimed = append(claimed, lease.GetNamespace())
	}
	if strings.Join(claimed, ",") != strings.Join(watched, ",") {
		t.Errorf("claimed %v, want %v", claimed, watched)
	}
}

// TestChart_RequiresWatchedNamespacesThatLeaveOutTheReleaseNamespace holds operator ADR 0114 decision 4
// (#2288): by default, and wherever the release namespace is watched, the manager's rights there would let
// it run a Pod as the connector and take its credential, so the chart renders nothing.
func TestChart_RequiresWatchedNamespacesThatLeaveOutTheReleaseNamespace(t *testing.T) {
	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"by default": {[]string{"--set-json=watchNamespaces=[]"}, "watchNamespaces is required"},
		"the release namespace alone": {
			[]string{`--set-json=watchNamespaces=["` + releaseNamespace + `"]`},
			"watchNamespaces holds the release namespace " + releaseNamespace,
		},
		"the release namespace among others": {
			[]string{`--set-json=watchNamespaces=["` + watched[0] + `","` + releaseNamespace + `"]`},
			"watchNamespaces holds the release namespace " + releaseNamespace,
		},
		"the release namespace with the connector off": {
			[]string{connectorOffFlag, `--set-json=watchNamespaces=["` + releaseNamespace + `"]`},
			"watchNamespaces holds the release namespace " + releaseNamespace,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := template(t, test.args...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("helm template = %v, want %q", err, test.want)
			}
		})
	}
	// The control: the chart's own default, rendered with no values file at all, is refused too, so a
	// default install never watches the release namespace.
	cmd := exec.Command(helm, "template", releaseName, chartDir, namespaceFlag, releaseNamespace)
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "watchNamespaces is required") {
		t.Fatalf("helm template with the chart's defaults = %v, %s; want watchNamespaces required", err, out)
	}
}

// TestChart_SupportsTheThreeKubernetesMinorsItsClientIsBuiltFor holds operator ADR 0114 decision 5: the
// chart's kubeVersion admits the minor of the k8s.io/api this module pins and the two before it, and
// helm refuses an older cluster.
func TestChart_SupportsTheThreeKubernetesMinorsItsClientIsBuiltFor(t *testing.T) {
	module, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	pinned := regexp.MustCompile(`(?m)^\s*k8s\.io/api v0\.(\d+)\.\d+`).FindSubmatch(module)
	if pinned == nil {
		t.Fatal("go.mod pins no k8s.io/api")
	}
	newest, err := strconv.Atoi(string(pinned[1]))
	if err != nil {
		t.Fatal(err)
	}
	chart, err := os.ReadFile(filepath.Join(chartDir, "Chart.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("kubeVersion: \">= 1.%d.0-0\"", newest-2)
	if !strings.Contains(string(chart), want) {
		t.Fatalf("Chart.yaml lacks %s, the floor of the three minors ending at 1.%d", want, newest)
	}
	for minor, admitted := range map[int]bool{newest - 3: false, newest - 2: true, newest: true} {
		_, err := template(t, fmt.Sprintf("--kube-version=1.%d.0", minor))
		if admitted && err != nil {
			t.Errorf("helm template for Kubernetes 1.%d = %v, want rendered", minor, err)
		}
		if !admitted && (err == nil || !strings.Contains(err.Error(), "kubeVersion")) {
			t.Errorf("helm template for Kubernetes 1.%d = %v, want refused by kubeVersion", minor, err)
		}
	}
}

// The connector keeps its serving certificate and key in a Secret the chart creates empty, and is told its
// name, so a restart serves the certificate it had; its right on that Secret is get and update, by name,
// and no create (ADR 0124).
func TestChart_KeepsTheServingCertificateInAnEmptySecretTheConnectorMayGetAndUpdateByName(t *testing.T) {
	objects := render(t)
	const name = "garam-connector-bot-token"

	secret := named[corev1.Secret](t, objects, secretKind, releaseNamespace, name)
	if len(secret.Data) != 0 || len(secret.StringData) != 0 {
		t.Errorf("the Secret holds data %v, want none: the connector writes it", secret.Data)
	}
	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	args := connector.Spec.Template.Spec.Containers[0].Args
	if !slices.Contains(args, "--bot-token-certificate-secret="+name) {
		t.Errorf("the connector's arguments = %q, want --bot-token-certificate-secret=%s", args, name)
	}
	role := named[rbacv1.Role](t, objects, kindRole, releaseNamespace, releaseName+"-connector")
	var found bool
	for _, rule := range role.Rules {
		if slices.Contains(rule.ResourceNames, name) {
			found = true
			if !slices.Equal(rule.Resources, []string{resourceSecrets}) || !slices.Equal(rule.Verbs, []string{"get", "update"}) {
				t.Errorf("the connector's right on %s = %v %v, want get and update on secrets", name, rule.Resources, rule.Verbs)
			}
		}
	}
	if !found {
		t.Errorf("the connector's Role names no right on the Secret %s", name)
	}
}

// The connector keeps its key pins in Secrets the chart creates empty, and is told each name; its right on
// them is get and update, by name, and no create (ADR 0131).
func TestChart_KeepsTheKeyPinsInEmptySecretsTheConnectorMayGetAndUpdateByName(t *testing.T) {
	objects := render(t)
	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	var names []string
	for _, arg := range connector.Spec.Template.Spec.Containers[0].Args {
		if value, ok := strings.CutPrefix(arg, "--key-pins-secrets="); ok {
			names = strings.Split(value, ",")
		}
	}
	if len(names) != 16 {
		t.Fatalf("--key-pins-secrets names %q, want 16 Secrets", names)
	}
	role := named[rbacv1.Role](t, objects, kindRole, releaseNamespace, releaseName+"-connector")
	for _, name := range names {
		secret := named[corev1.Secret](t, objects, secretKind, releaseNamespace, name)
		if len(secret.Data) != 0 || len(secret.StringData) != 0 {
			t.Errorf("the Secret %s holds data, want none: the connector writes it", name)
		}
		var rules []rbacv1.PolicyRule
		for _, rule := range role.Rules {
			if slices.Contains(rule.ResourceNames, name) {
				rules = append(rules, rule)
			}
		}
		if len(rules) != 1 || !slices.Equal(rules[0].Resources, []string{resourceSecrets}) ||
			!slices.Equal(rules[0].Verbs, []string{"get", "update"}) {
			t.Errorf("the connector's rights on %s = %v, want get and update on secrets", name, rules)
		}
	}
}

// No step of an upgrade or an uninstall deletes a definition, and with it every object of its kind: the
// chart renders no hook and no Job, and gives no program a right to change one (garam ADR 0442 decision 15).
func TestChart_RendersNothingThatDeletesADefinition(t *testing.T) {
	for name, args := range map[string][]string{
		"the default values": nil, "every workspace place": sandboxWorkspaceValues, "the tool proxy": sandboxProxyValues,
		caseGaramOff: garamOffValues, caseConnectorOff: {connectorOffFlag},
	} {
		objects := render(t, args...)
		for _, object := range objects {
			_, hook := object.GetAnnotations()["helm.sh/hook"]
			if hook || object.GetKind() == "Job" || object.GetKind() == "CronJob" {
				t.Errorf("%s: %s %s is rendered, a hook or a Job", name, object.GetKind(), object.GetName())
			}
			if object.GetKind() == "CustomResourceDefinition" {
				t.Errorf("%s: the definition %s is a template, which helm deletes with its release", name, object.GetName())
			}
		}
		for _, role := range typed[rbacv1.ClusterRole](t, objects, "ClusterRole") {
			for _, granted := range rights(role.Rules) {
				if granted.resource == definitionsResource && granted.verb != verbGet {
					t.Errorf("%s: %s may %s a definition", name, role.Name, granted.verb)
				}
			}
		}
	}
}
