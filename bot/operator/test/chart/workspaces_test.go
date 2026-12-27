//go:build chart

package chart

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// sandboxGroup is the API group of the sandbox kinds, and policyVerbs the agent-sandbox provider's verbs on a
// Sandbox's EgressPolicy (operator ADR 0120).
const sandboxGroup = "sandbox.garam.sh"

var policyVerbs = []string{verbGet, verbCreate, verbUpdate, verbDelete}

// workspaceNamespace is the workspace namespace workspaceValues name (ADR 0099 decision 4).
const workspaceNamespace = "garam-workspaces"

// helperImage and agentImage are workspaceValues's file helper and claude-code image.
var (
	helperImage = "example.com/garam/bot/workspace-helper:0123456789ab@sha256:" + strings.Repeat("4", 64)
	agentImage  = "example.com/garam-bot/agent-claude-code:0123456789ab@sha256:" + strings.Repeat("5", 64)
)

// workspaceValues turn the bots' workspaces on, with every value they require.
var workspaceValues = []string{
	"--set=workspaces.namespace=" + workspaceNamespace,
	"--set=images.workspaceHelper=" + helperImage,
	"--set=images.agents.claude-code=" + agentImage,
	"--set=workspaces.pod.egressLLMURL=https://gateway.example",
	"--set=workspaces.pod.toolProxyURL=https://tools.example",
	`--set-json=workspaces.pod.egress=[{"cidr":"10.96.0.10/32","protocol":"udp","port":53},` +
		`{"cidr":"10.30.0.0/24","protocol":"tcp","port":8443,"endPort":8444}]`,
}

// sandboxWorkspaceValues add the agent-sandbox place to workspaceValues (bot ADR 0095).
var sandboxWorkspaceValues = append(slices.Clone(workspaceValues),
	"--set=workspaces.provider=agent-sandbox",
	"--set=workspaces.agentSandbox.namespace="+sandboxNamespace,
	"--set=workspaces.agentSandbox.runtimeClass="+sandboxRuntimeClass,
	"--set=workspaces.agentSandbox.egressLLMURL=https://gateway.sandbox.example",
	"--set=workspaces.agentSandbox.toolProxyURL=https://tools.sandbox.example",
)

// sandboxNamespace is the agent-sandbox place's namespace in sandboxWorkspaceValues.
const sandboxNamespace = "garam-sandboxes"

// sandboxRuntimeClass is the RuntimeClass sandboxWorkspaceValues name: the chart has no default for it.
const sandboxRuntimeClass = "test-runtime-class"

// workspaceFlags are the connector's flags of interface 7 (cmd/connector/workspaces.go).
var workspaceFlags = []string{
	"--workspace-", "--agent-image", "--max-dials", "--bot-harness-context", "--pod-", "--agent-sandbox-",
	"--tool-proxy-", "--api-audience",
}

// workspaceArgs are the connector's interface 7 arguments in a render.
func workspaceArgs(t *testing.T, objects []unstructured.Unstructured) []string {
	t.Helper()
	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	var found []string
	for _, arg := range connector.Spec.Template.Spec.Containers[0].Args {
		if slices.ContainsFunc(workspaceFlags, func(prefix string) bool { return strings.HasPrefix(arg, prefix) }) {
			found = append(found, arg)
		}
	}
	return found
}

// providerRights are the Pod provider's rights, as the Role its conformance suite runs under grants
// them (pkg/podworkspace/testdata/rbac.yaml).
func providerRights(t *testing.T) map[right]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "pkg", "podworkspace", "testdata", "rbac.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	objects, err := decode(bytes.TrimSpace(data))
	if err != nil {
		t.Fatal(err)
	}
	all := map[right]bool{}
	for _, role := range typed[rbacv1.Role](t, objects, kindRole) {
		for _, r := range rights(role.Rules) {
			all[r] = true
		}
	}
	if len(all) == 0 {
		t.Fatal("the Pod provider's Role grants nothing")
	}
	return all
}

// liveBotGet is the right the deletion sweep reads a Bot live with (ADR 0099 decision 6).
var liveBotGet = right{"bot.garam.sh", "bots", readVerbs[0]}

func TestChart_ServesTheBotsWorkspacesOnlyWhereANamespaceIsSet(t *testing.T) {
	off := render(t)
	if args := workspaceArgs(t, off); len(args) != 0 {
		t.Errorf("with workspaces.namespace unset the connector is given %v", args)
	}
	for _, object := range off {
		if object.GetKind() == "Namespace" || object.GetNamespace() == workspaceNamespace {
			t.Errorf("with workspaces.namespace unset %s %s/%s is rendered",
				object.GetKind(), object.GetNamespace(), object.GetName())
		}
	}
	// Both are the bots' workspaces' alone: the deletion sweep's live read, and the availability pass's
	// list of the Bots' Pods (bot ADR 0143).
	ofWorkspaces := []right{liveBotGet, {"", resourcePods, verbList}}
	for _, namespace := range watched {
		granted := rights(roles(t, off)[namespace+"/"+releaseName+"-connector-watched"].Rules)
		for _, r := range ofWorkspaces {
			if slices.Contains(granted, r) {
				t.Errorf("with workspaces.namespace unset the connector holds %+v in %s", r, namespace)
			}
		}
	}

	on := render(t, workspaceValues...)
	want := []string{
		"--workspace-namespace=" + workspaceNamespace,
		"--workspace-provider=pod",
		"--workspace-default-cpu=1",
		"--workspace-default-memory=2Gi",
		"--workspace-default-disk=2Gi",
		"--workspace-audience=garam-workspace",
		"--agent-image=claude-code=" + agentImage,
		"--workspace-helper-image=" + helperImage,
		"--max-dials=256",
		"--bot-harness-context=search",
		"--pod-workspace-enforces-egress=true",
		"--pod-workspace-grow-disk=false",
		"--pod-egress-llm-url=https://gateway.example",
		"--pod-tool-proxy-url=https://tools.example",
		"--pod-workspace-egress=10.96.0.10/32/udp/53,10.30.0.0/24/tcp/8443-8444",
	}
	if got := workspaceArgs(t, on); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the connector's workspace arguments = %v, want %v", got, want)
	}
	for _, namespace := range watched {
		granted := rights(roles(t, on)[namespace+"/"+releaseName+"-connector-watched"].Rules)
		for _, r := range ofWorkspaces {
			if !slices.Contains(granted, r) {
				t.Errorf("the connector lacks %+v in %s", r, namespace)
			}
		}
	}
	if got := workspaceArgs(t, render(t, append(slices.Clone(workspaceValues),
		"--set=workspaces.pod.enforcesNetworkPolicy=false")...)); !slices.Contains(got,
		"--pod-workspace-enforces-egress=false") {
		t.Errorf("with workspaces.pod.enforcesNetworkPolicy false the connector is given %v", got)
	}
}

func TestChart_RendersTheWorkspaceNamespaceForItsReleaseEnforcingPodSecurityRestricted(t *testing.T) {
	namespaces := typed[corev1.Namespace](t, render(t, workspaceValues...), "Namespace")
	if len(namespaces) != 1 || namespaces[0].Name != workspaceNamespace {
		t.Fatalf("the chart renders the Namespaces %+v, want %s alone", namespaces, workspaceNamespace)
	}
	labels := namespaces[0].Labels
	if got := labels["bot.garam.sh/workspace-release"]; got != releaseNamespace+"."+releaseName {
		t.Errorf("the workspace namespace's release label = %q, want %s.%s", got, releaseNamespace, releaseName)
	}
	if got := labels["pod-security.kubernetes.io/enforce"]; got != podSecurityRestricted {
		t.Errorf("the workspace namespace enforces PodSecurity %q, want restricted", got)
	}
}

func TestChart_GrantsTheConnectorThePodProvidersRightsInTheWorkspaceNamespaceAlone(t *testing.T) {
	objects := render(t, workspaceValues...)
	want := providerRights(t)
	var found []rbacv1.Role
	for key, role := range roles(t, objects) {
		if role.Namespace == workspaceNamespace {
			found = append(found, role)
			continue
		}
		if !strings.HasPrefix(role.Name, releaseName+"-connector") {
			continue
		}
		// The connector reads and lists the Pods of a watched namespace, to bind a credential to one and
		// to see that a bot's process ended, and holds none of the provider's other rights there: no exec,
		// port-forward or Pod creation that reaches a bot's process.
		for _, r := range rights(role.Rules) {
			if r == (right{"", resourcePods, verbGet}) || r == (right{"", resourcePods, verbList}) {
				continue
			}
			if want[r] {
				t.Errorf("Role %s grants the Pod provider's %+v outside the workspace namespace", key, r)
			}
		}
	}
	if len(found) != 1 || found[0].Name != releaseName+"-connector-workspaces" {
		t.Fatalf("the workspace namespace holds the Roles %+v, want %s-connector-workspaces alone", found, releaseName)
	}
	granted := map[right]bool{}
	for _, rule := range found[0].Rules {
		for _, r := range rights([]rbacv1.PolicyRule{rule}) {
			if r.resource == "serviceaccounts" {
				if strings.Join(rule.ResourceNames, ",") != "default" || (r.verb != readVerbs[0] && r.verb != verbUpdate) {
					t.Errorf("the workspace Role grants %v on ServiceAccounts %v, want get and update on default alone",
						rule.Verbs, rule.ResourceNames)
				}
				continue
			}
			granted[r] = true
			if !want[r] {
				t.Errorf("the workspace Role grants %+v, which the Pod provider does not use", r)
			}
		}
	}
	for r := range want {
		if !granted[r] {
			t.Errorf("the workspace Role lacks the Pod provider's %+v", r)
		}
	}
	for _, binding := range typed[rbacv1.RoleBinding](t, objects, "RoleBinding") {
		if binding.Namespace == workspaceNamespace && binding.RoleRef.Name != found[0].Name {
			t.Errorf("RoleBinding %s binds %s in the workspace namespace", binding.Name, binding.RoleRef.Name)
		}
	}
}

// With workspaces.pod.growDisk the connector reads the storage classes cluster-wide, and nothing else:
// beside the definitions read, the one cluster right is get and list on StorageClasses, bound to the
// connector's ServiceAccount alone (operator ADR 0112). Off, the default, the chart renders none
// (TestChart_RendersNoClusterRightButTheDefinitionsReadAndNoInboundPathFromOutside).
func TestChart_GrantsTheConnectorTheStorageClassesReadAloneWhereGrowDiskIsOn(t *testing.T) {
	objects := render(t, append(slices.Clone(workspaceValues), "--set=workspaces.pod.growDisk=true")...)
	if args := workspaceArgs(t, objects); !slices.Contains(args, "--pod-workspace-grow-disk=true") {
		t.Errorf("the connector's arguments = %q, want it told to read the storage classes", args)
	}
	name := releaseName + "-connector-storage-classes"
	ownRoles := []string{"ClusterRole " + name, "ClusterRoleBinding " + name}
	if found := beyondDefinitionsRead(objects); !slices.Equal(found, ownRoles) {
		t.Fatalf("the cluster rights rendered = %q, want the connector's storage classes ClusterRole and its binding",
			found)
	}
	role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", name)
	want := []rbacv1.PolicyRule{
		{APIGroups: []string{"storage.k8s.io"}, Resources: []string{"storageclasses"}, Verbs: []string{verbGet, verbList}},
	}
	if !reflect.DeepEqual(role.Rules, want) {
		t.Errorf("the ClusterRole's rules = %+v, want %+v", role.Rules, want)
	}
	binding := named[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding", "", name)
	if binding.RoleRef.Name != name || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the ClusterRoleBinding binds %s to %+v, want %s to the connector's ServiceAccount alone",
			binding.RoleRef.Name, binding.Subjects, name)
	}
}

// With the agent-sandbox place on the connector reads, by name, the RuntimeClass its Sandboxes run under
// and nothing else cluster-wide, bound to its ServiceAccount alone, which it reports the annotation of
// (cluster-connection REP-16). With the place off, or garam off, the chart renders none.
func TestChart_GrantsTheConnectorTheRuntimeClassReadAloneWhereTheAgentSandboxPlaceIsOn(t *testing.T) {
	withClass := func(class string) []string {
		return append(slices.Clone(sandboxWorkspaceValues), "--set=workspaces.agentSandbox.runtimeClass="+class)
	}
	objects := render(t, withClass("sandbox-class")...)
	name := releaseName + "-connector-runtime-class"
	role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", name)
	want := []rbacv1.PolicyRule{{
		APIGroups: []string{"node.k8s.io"}, Resources: []string{"runtimeclasses"},
		ResourceNames: []string{"sandbox-class"}, Verbs: []string{verbGet},
	}}
	if !reflect.DeepEqual(role.Rules, want) {
		t.Errorf("the ClusterRole's rules = %+v, want %+v", role.Rules, want)
	}
	binding := named[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding", "", name)
	if binding.RoleRef.Name != name || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the ClusterRoleBinding binds %s to %+v, want %s to the connector's ServiceAccount alone",
			binding.RoleRef.Name, binding.Subjects, name)
	}
	renamed := render(t, withClass("other")...)
	if got := named[rbacv1.ClusterRole](t, renamed, "ClusterRole", "", name).Rules; len(got) != 1 ||
		!slices.Equal(got[0].ResourceNames, []string{"other"}) {
		t.Errorf("with runtimeClass other the ClusterRole's rules = %+v, want the one class named", got)
	}
	for label, args := range map[string][]string{
		"the place off": workspaceValues, "garam off": append(slices.Clone(garamOffValues), sandboxWorkspaceValues...),
	} {
		for _, found := range forbidden(render(t, args...)) {
			if slices.Contains(runtimeClassRead, found) {
				t.Errorf("with %s the chart renders %s", label, found)
			}
		}
	}
}

func TestChart_GivesTheConnectorTheAgentSandboxPlaceAndItsRightsInItsNamespaceAlone(t *testing.T) {
	if args := workspaceArgs(t, render(t, workspaceValues...)); slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, "--agent-sandbox-")
	}) {
		t.Errorf("with workspaces.agentSandbox off the connector is given %v", args)
	}
	objects := render(t, sandboxWorkspaceValues...)
	got := workspaceArgs(t, objects)
	for _, arg := range []string{
		"--agent-sandbox-namespace=" + sandboxNamespace,
		"--agent-sandbox-runtime-class=" + sandboxRuntimeClass,
		"--agent-sandbox-stop-grace=30s",
		"--agent-sandbox-data-volume=claim",
		"--agent-sandbox-egress-llm-url=https://gateway.sandbox.example",
		"--agent-sandbox-tool-proxy-url=https://tools.sandbox.example",
	} {
		if !slices.Contains(got, arg) {
			t.Errorf("the connector's workspace arguments %v lack %s", got, arg)
		}
	}
	namespace := named[corev1.Namespace](t, objects, "Namespace", "", sandboxNamespace)
	if namespace.Labels["pod-security.kubernetes.io/enforce"] != podSecurityRestricted {
		t.Errorf("namespace %s is labelled %v, want PodSecurity restricted enforced", sandboxNamespace, namespace.Labels)
	}
	role := named[rbacv1.Role](t, objects, kindRole, sandboxNamespace, releaseName+"-connector-agent-sandbox")
	want := []rbacv1.PolicyRule{
		{APIGroups: []string{"agents.x-k8s.io"}, Resources: []string{"sandboxes"},
			Verbs: []string{verbGet, verbList, verbWatch, verbCreate, "patch", verbDelete}},
		{APIGroups: []string{""}, Resources: []string{"pods/exec", "pods/portforward"}, Verbs: []string{verbCreate}},
		{APIGroups: []string{sandboxGroup}, Resources: []string{"egresspolicies"}, Verbs: policyVerbs},
		{APIGroups: []string{""}, Resources: []string{resourcePods}, Verbs: []string{verbGet}},
	}
	if !reflect.DeepEqual(role.Rules, want) {
		t.Errorf("the agent-sandbox Role grants %+v, want %+v", role.Rules, want)
	}
	binding := named[rbacv1.RoleBinding](
		t, objects, "RoleBinding", sandboxNamespace, releaseName+"-connector-agent-sandbox")
	if binding.RoleRef.Name != role.Name || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the agent-sandbox RoleBinding binds %s to %+v, want it to the connector alone",
			binding.RoleRef.Name, binding.Subjects)
	}
	for _, object := range objects {
		if object.GetNamespace() == sandboxNamespace && object.GetKind() != kindRole && object.GetKind() != "RoleBinding" {
			t.Errorf("%s %s rendered in the agent-sandbox namespace", object.GetKind(), object.GetName())
		}
	}
}

// The gateway names a workspace by its Pod's UID, so a connector that takes its events lists the Pods of
// the agent-sandbox namespace too.
func TestChart_ListsTheSandboxesPodsWhereTheConnectorTakesUsageEvents(t *testing.T) {
	rules := func(args []string) []rbacv1.PolicyRule {
		return named[rbacv1.Role](
			t, render(t, args...), kindRole, sandboxNamespace, releaseName+"-connector-agent-sandbox").Rules
	}
	without := rules(sandboxWorkspaceValues)
	with := rules(append(slices.Clone(sandboxWorkspaceValues), `--set-json=connector.usage.senders=`+
		`[{"namespace":"egress-gateway","serviceAccount":"sluice","podLabels":{"app":"sluice"}}]`))
	want := slices.Clone(without)
	last := len(want) - 1
	want[last].Verbs = append(slices.Clone(want[last].Verbs), verbList)
	if want[last].Resources[0] != resourcePods || !reflect.DeepEqual(with, want) {
		t.Errorf("with a usage sender the agent-sandbox Role grants %+v, want %+v", with, want)
	}
}

func TestChart_RefusesAWorkspaceConfigurationTheConnectorWouldRefuse(t *testing.T) {
	for name, args := range map[string][]string{
		"pod workspaces": workspaceValues, "agent-sandbox workspaces": sandboxWorkspaceValues,
	} {
		if _, err := template(t, args...); err != nil {
			t.Fatalf("control: the whole %s configuration renders: %v", name, err)
		}
	}
	notByDigest := "example.com/garam/bot/workspace-helper@sha256:" + strings.Repeat("4", 64)
	for name, test := range map[string]struct {
		base []string
		set  []string
		want string
	}{
		"the release namespace": {workspaceValues, []string{"--set=workspaces.namespace=" + releaseNamespace},
			"is the release namespace or a watched one"},
		"a watched namespace": {workspaceValues, []string{"--set=workspaces.namespace=" + watched[1]},
			"is the release namespace or a watched one"},
		"no helper image": {workspaceValues, []string{"--set=images.workspaceHelper="},
			"images.workspaceHelper must be"},
		"a helper image not by tag and digest": {workspaceValues, []string{"--set=images.workspaceHelper=" + notByDigest},
			"images.workspaceHelper must be"},
		"an agent image not by digest": {workspaceValues, []string{"--set=images.agents.claude-code=example.com/a:1"},
			"images.agents.claude-code must be"},
		"the old model gateway URL of the Pod provider": {workspaceValues,
			[]string{"--set=workspaces.pod.modelGatewayURL=https://gateway.example"},
			"workspaces.pod.modelGatewayURL is now workspaces.pod.egressLLMURL"},
		"the old model gateway URL of agent-sandbox": {sandboxWorkspaceValues,
			[]string{"--set=workspaces.agentSandbox.modelGatewayURL=https://gateway.example"},
			"workspaces.agentSandbox.modelGatewayURL is now workspaces.agentSandbox.egressLLMURL"},
		"the old model gateway URL where workspaces are off": {nil,
			[]string{"--set=workspaces.pod.modelGatewayURL=https://gateway.example"},
			"workspaces.pod.modelGatewayURL is now workspaces.pod.egressLLMURL"},
		"both places on and no provider named": {sandboxWorkspaceValues, []string{"--set=workspaces.provider="},
			"workspaces.provider is required"},
		"the agent-sandbox provider without its place": {workspaceValues,
			[]string{"--set=workspaces.provider=agent-sandbox"},
			"workspaces.provider is agent-sandbox without workspaces.agentSandbox.namespace"},
		"a provider that is neither": {workspaceValues, []string{"--set=workspaces.provider=machine"},
			"is neither pod nor agent-sandbox"},
		"no default disk": {workspaceValues, []string{"--set=workspaces.defaultResources.disk="},
			"workspaces.defaultResources.disk is required"},
		"no egress LLM URL": {workspaceValues, []string{"--set=workspaces.pod.egressLLMURL="},
			"workspaces.pod.egressLLMURL is required"},
		"no tool proxy": {workspaceValues, []string{"--set=workspaces.pod.toolProxyURL="},
			"workspaces.pod.toolProxyURL is required"},
		"no egress": {workspaceValues, []string{"--set-json=workspaces.pod.egress=[]"},
			"workspaces.pod.egress must include a rule to port 53"},
		"egress without DNS": {workspaceValues, []string{
			`--set-json=workspaces.pod.egress=[{"cidr":"10.30.0.0/24","protocol":"tcp","port":54,"endPort":443}]`,
		}, "workspaces.pod.egress must include a rule to port 53"},
		"a rule with no cidr": {workspaceValues, []string{
			`--set-json=workspaces.pod.egress=[{"protocol":"udp","port":53}]`,
		}, "workspaces.pod.egress: each rule names a cidr"},
		"agent-sandbox values without its namespace": {workspaceValues,
			[]string{"--set=workspaces.agentSandbox.toolProxyURL=https://t.example"},
			"workspaces.agentSandbox is set without workspaces.agentSandbox.namespace"},
		"the agent-sandbox namespace is the workspace namespace": {sandboxWorkspaceValues,
			[]string{"--set=workspaces.agentSandbox.namespace=" + workspaceNamespace},
			"is the release namespace, a watched one or workspaces.namespace"},
		"the agent-sandbox namespace is a watched one": {sandboxWorkspaceValues,
			[]string{"--set=workspaces.agentSandbox.namespace=" + watched[0]},
			"is the release namespace, a watched one or workspaces.namespace"},
		"agent-sandbox with no model gateway": {sandboxWorkspaceValues,
			[]string{"--set=workspaces.agentSandbox.egressLLMURL="},
			"workspaces.agentSandbox.egressLLMURL is required"},
		"agent-sandbox with no tool proxy": {sandboxWorkspaceValues,
			[]string{"--set=workspaces.agentSandbox.toolProxyURL="},
			"workspaces.agentSandbox.toolProxyURL is required"},
		"workspace values without a namespace": {workspaceValues, []string{"--set=workspaces.namespace="},
			"is set without workspaces.namespace"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := template(t, append(slices.Clone(test.base), test.set...)...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("a render with %v = %v, want refused with %q", test.set, err, test.want)
			}
		})
	}
}

// managerConnectorArgs are the manager's arguments naming the connector, its trust and both audiences.
func managerConnectorArgs(t *testing.T, objects []unstructured.Unstructured) []string {
	t.Helper()
	manager := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-manager")
	var found []string
	for _, arg := range manager.Spec.Template.Spec.Containers[0].Args {
		for _, flag := range []string{
			"--connector-url=", "--trust-configmap=", "--bot-token-audience=", "--workspace-audience=",
		} {
			if strings.HasPrefix(arg, flag) {
				found = append(found, arg)
			}
		}
	}
	return found
}

func TestChart_GivesTheManagerTheConnectorAndTheWorkspaceAudienceTheConnectorChecks(t *testing.T) {
	objects := render(t, workspaceValues...)
	want := []string{
		"--connector-url=https://garam-connector." + releaseNamespace + ".svc:8443",
		"--trust-configmap=garam-connector-trust",
		"--bot-token-audience=garam-connector",
		"--workspace-audience=garam-workspace",
	}
	if got := managerConnectorArgs(t, objects); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the manager's connector arguments = %v, want %v", got, want)
	}
	if !slices.Contains(workspaceArgs(t, objects), want[3]) {
		t.Errorf("the connector checks another audience than the manager projects: %v", workspaceArgs(t, objects))
	}

	off := render(t, connectorOffFlag)
	if got := managerConnectorArgs(t, off); len(got) != 0 {
		t.Errorf("with the connector off the manager is given %v, so every Bot would wait for its trust", got)
	}
}

// nodeAPIValues turn the node API on at the agent-sandbox place (operator ADR 0117).
var nodeAPIValues = append(slices.Clone(sandboxWorkspaceValues),
	"--set=workspaces.agentSandbox.nodeAPI.caConfigMap.name=mvmd-node-roots",
	"--set=workspaces.agentSandbox.nodeAPI.cidr=10.0.0.0/16",
)

func TestChart_GivesTheConnectorTheNodeAPIWhereItsRootsAreNamed(t *testing.T) {
	off := render(t, sandboxWorkspaceValues...)
	if args := workspaceArgs(t, off); slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, "--agent-sandbox-node-api-")
	}) {
		t.Errorf("with no node API roots the connector is given %v", args)
	}
	for _, object := range off {
		if object.GetName() == releaseName+"-connector-node-api" {
			t.Errorf("with no node API roots %s %s is rendered", object.GetKind(), object.GetName())
		}
	}

	objects := render(t, nodeAPIValues...)
	got := workspaceArgs(t, objects)
	for _, arg := range []string{
		"--agent-sandbox-node-api-credential-file=/var/run/secrets/sandbox-node-api/token",
		"--agent-sandbox-node-api-audience=sandbox-node-api",
		"--agent-sandbox-node-api-ca-file=/etc/garam-connector/node-api-roots/ca.crt",
	} {
		if !slices.Contains(got, arg) {
			t.Errorf("the connector's workspace arguments %v lack %s", got, arg)
		}
	}
	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	var audience string
	for _, volume := range connector.Spec.Template.Spec.Volumes {
		if volume.Name == "node-api-credential" && volume.Projected != nil {
			audience = volume.Projected.Sources[0].ServiceAccountToken.Audience
		}
	}
	if audience != "sandbox-node-api" {
		t.Errorf("the node API credential is projected for %q, want sandbox-node-api", audience)
	}
	binding := named[rbacv1.RoleBinding](t, objects, "RoleBinding", sandboxNamespace, releaseName+"-connector-node-api")
	if binding.RoleRef.Kind != "ClusterRole" || binding.RoleRef.Name != "sandbox-node-api" || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the node API RoleBinding binds %s %s to %+v, want sandbox-node-api to the connector alone",
			binding.RoleRef.Kind, binding.RoleRef.Name, binding.Subjects)
	}
	if _, err := template(t, slices.DeleteFunc(slices.Clone(nodeAPIValues), func(arg string) bool {
		return strings.Contains(arg, "nodeAPI.cidr")
	})...); err == nil {
		t.Error("the node API is rendered without the nodes' CIDR its egress needs")
	}
}

// workspaces.agentSandbox.dataVolume reaches the connector as the flag, "none" included: a cluster whose
// RuntimeClass takes no claim sets it, and the Sandbox's /workspace is then an emptyDir the provider adds
// (bot ADR 0103, operator ADR 0126), so the chart adds no fsGroup or volume of its own.
func TestChart_GivesTheAgentSandboxPlaceItsDataVolume(t *testing.T) {
	got := workspaceArgs(t, render(t, append(slices.Clone(sandboxWorkspaceValues),
		"--set=workspaces.agentSandbox.dataVolume=none")...))
	if !slices.Contains(got, "--agent-sandbox-data-volume=none") {
		t.Errorf("the connector's workspace arguments %v lack --agent-sandbox-data-volume=none", got)
	}
	for _, arg := range got {
		if strings.Contains(strings.ToLower(arg), "fsgroup") {
			t.Errorf("the connector is given %q, but the emptyDir is open to every uid and needs no group", arg)
		}
	}
}

// workspaces.agentSandbox.storageClass reaches the connector as the flag, and with none set the claims
// take the cluster's default class, so no flag is given (bot ADR 0103).
func TestChart_GivesTheAgentSandboxPlaceItsStorageClass(t *testing.T) {
	got := workspaceArgs(t, render(t, append(slices.Clone(sandboxWorkspaceValues),
		"--set=workspaces.agentSandbox.storageClass=keeps-files")...))
	if !slices.Contains(got, "--agent-sandbox-storage-class=keeps-files") {
		t.Errorf("the connector's workspace arguments %v lack --agent-sandbox-storage-class=keeps-files", got)
	}
	for _, arg := range workspaceArgs(t, render(t, slices.Clone(sandboxWorkspaceValues)...)) {
		if strings.HasPrefix(arg, "--agent-sandbox-storage-class") {
			t.Errorf("with no storageClass set the connector is given %q", arg)
		}
	}
}

// The namespace holds the Sandboxes and their claims, so neither an uninstall nor an upgrade that names
// another namespace may delete it (operator ADR 0129).
func TestChart_KeepsTheAgentSandboxPlacesNamespace(t *testing.T) {
	objects := render(t, slices.Clone(sandboxWorkspaceValues)...)
	kept := named[corev1.Namespace](t, objects, "Namespace", "", sandboxNamespace)
	if got := kept.Annotations["helm.sh/resource-policy"]; got != "keep" {
		t.Errorf("the Namespace %s's resource policy = %q, want keep", sandboxNamespace, got)
	}
}

// Without the value the place keeps a claim, so the provider adds no emptyDir (operator ADR 0126).
func TestChart_KeepsTheAgentSandboxPlacesClaimByDefault(t *testing.T) {
	got := workspaceArgs(t, render(t, slices.Clone(sandboxWorkspaceValues)...))
	if slices.Contains(got, "--agent-sandbox-data-volume=none") {
		t.Errorf("the connector's workspace arguments %v name none with no dataVolume set", got)
	}
}

func TestChart_NamesTheProviderNewWorkspacesAreMadeAt(t *testing.T) {
	for provider, args := range map[string][]string{
		"agent-sandbox": sandboxWorkspaceValues,
		"pod":           append(slices.Clone(sandboxWorkspaceValues), "--set=workspaces.provider=pod"),
	} {
		if got := workspaceArgs(t, render(t, args...)); !slices.Contains(got, "--workspace-provider="+provider) {
			t.Errorf("the connector's workspace arguments = %v, want the provider %s", got, provider)
		}
	}
}
