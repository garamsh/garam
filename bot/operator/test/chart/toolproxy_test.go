//go:build chart

package chart

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// proxyImage is proxyValues's tool proxy image.
var proxyImage = "example.com/garam/bot/operator-tool-proxy:0123456789ab@sha256:" + strings.Repeat("7", 64)

// proxyValues run the chart's tool proxy for the Pod workspaces (operator ADR 0101): workspaceValues
// without the Pod workspaces' own tool proxy URL, which the chart then derives.
var proxyValues = append(slices.DeleteFunc(slices.Clone(workspaceValues), func(arg string) bool {
	return strings.HasPrefix(arg, "--set=workspaces.pod.toolProxyURL=")
}), "--set=toolProxy.enabled=true", "--set=toolProxy.namespace="+proxyNamespace,
	"--set=toolProxy.credentialsNamespace="+credentialsNamespace, "--set=images.toolProxy="+proxyImage,
	"--set-json=toolProxy.ownRanges=[\"10.96.0.0/12\",\"10.244.0.0/16\"]")

const (
	// proxyNamespace is proxyValues's tool proxy namespace.
	proxyNamespace = "garam-tool-proxy"
	// credentialsNamespace is proxyValues's namespace of the Bots' tool Secrets.
	credentialsNamespace = "garam-tool-credentials"
	proxyName            = releaseName + "-tool-proxy"
	proxyService         = "garam-tool-proxy"
	proxySigningSecret   = "garam-tool-proxy-signing-key"
	proxyServingSecret   = "garam-tool-proxy-serving"
	proxyTrust           = "garam-tool-proxy-trust"
	proxyPort            = 8443
	proxyIssuePort       = 8444
	// toolRelayPort is the connector's port the proxy relays the task tools to.
	toolRelayPort = 8445
	// proxyCredentialPath is where the connector's credential of the proxy's audience is mounted, from
	// the volume proxyCredential.
	proxyCredentialPath = "/var/run/secrets/garam-tool-proxy"
	proxyCredential     = "tool-proxy-credential"
)

// httpsPort is the name of the proxy's tool surface port, which its probes reach.
const httpsPort = "https"

// proxyObjects are the objects of a render the tool proxy's names name.
func proxyObjects(objects []unstructured.Unstructured) []string {
	var found []string
	for _, object := range objects {
		if strings.Contains(object.GetName(), "tool-proxy") {
			found = append(found, object.GetKind()+" "+object.GetNamespace()+"/"+object.GetName())
		}
	}
	return found
}

// proxyArgs are the connector's arguments of the tool proxy.
func proxyArgs(t *testing.T, objects []unstructured.Unstructured) []string {
	t.Helper()
	var found []string
	for _, arg := range workspaceArgs(t, objects) {
		if strings.Contains(arg, "tool-proxy") {
			found = append(found, arg)
		}
	}
	return found
}

func TestChart_RunsTheToolProxyInANamespaceOfItsOwn(t *testing.T) {
	on := render(t, proxyValues...)
	for _, name := range []string{proxyNamespace, credentialsNamespace} {
		namespace := named[corev1.Namespace](t, on, "Namespace", "", name)
		if got := namespace.Labels["pod-security.kubernetes.io/enforce"] + " " +
			namespace.Annotations["helm.sh/resource-policy"]; got != "restricted keep" {
			t.Errorf("the Namespace %s = %+v, want PodSecurity restricted, kept on uninstall", name, namespace.ObjectMeta)
		}
	}
	elsewhere := []string{
		"Namespace /" + proxyNamespace,
		"Role " + credentialsNamespace + "/" + proxyName + "-credentials",
		"RoleBinding " + credentialsNamespace + "/" + proxyName + "-credentials",
		"Role " + releaseNamespace + "/" + proxyName + "-pods",
		"RoleBinding " + releaseNamespace + "/" + proxyName + "-pods",
		"NetworkPolicy " + workspaceNamespace + "/" + releaseName + "-workspaces-tool-proxy",
	}
	for _, found := range proxyObjects(on) {
		if !strings.Contains(found, " "+proxyNamespace+"/") && !slices.Contains(elsewhere, found) {
			t.Errorf("%s is rendered outside the proxy's namespace", found)
		}
	}
}

func TestChart_RunsTheToolProxyOnlyWhereItIsOn(t *testing.T) {
	off := render(t, workspaceValues...)
	if found := proxyObjects(off); len(found) != 0 {
		t.Errorf("with toolProxy off the chart renders %v", found)
	}
	if got := proxyArgs(t, off); strings.Join(got, " ") != "--pod-tool-proxy-url=https://tools.example" {
		t.Errorf("with toolProxy off the connector's proxy arguments = %v, want the given URL alone", got)
	}

	on := render(t, proxyValues...)
	host := proxyService + "." + proxyNamespace + ".svc"
	want := []string{
		"--pod-tool-proxy-url=https://" + host,
		fmt.Sprintf("--pod-tool-proxy-issue-url=https://%s:%d", host, proxyIssuePort),
		"--pod-tool-proxy-trust-configmap=" + proxyNamespace + "/" + proxyTrust,
		"--tool-proxy-credential-file=" + proxyCredentialPath + "/token",
	}
	if got := proxyArgs(t, on); strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the connector's proxy arguments = %v, want %v", got, want)
	}

	proxy := named[appsv1.Deployment](t, on, "Deployment", proxyNamespace, proxyName)
	if proxy.Spec.Replicas == nil || *proxy.Spec.Replicas != 2 {
		t.Errorf("the proxy's replicas = %v, want 2", proxy.Spec.Replicas)
	}
	pod := proxy.Spec.Template.Spec
	if pod.ServiceAccountName != proxyName {
		t.Errorf("the proxy runs as %q, want its own ServiceAccount %s", pod.ServiceAccountName, proxyName)
	}
	if len(pod.Volumes) != 0 {
		t.Errorf("the proxy's volumes = %+v, want none: it reads every credential through the API server", pod.Volumes)
	}
	container := pod.Containers[0]
	wantArgs := []string{
		fmt.Sprintf("--listen-address=:%d", proxyPort),
		fmt.Sprintf("--issue-address=:%d", proxyIssuePort),
		"--namespace=" + proxyNamespace,
		"--credentials-namespace=" + credentialsNamespace,
		"--service=" + proxyService,
		"--serving-secret=" + proxyServingSecret,
		"--trust-configmap=" + proxyTrust,
		"--signing-key-secret=" + proxySigningSecret,
		"--issuer=" + releaseNamespace + "/" + releaseName + "-connector",
		fmt.Sprintf("--relay-url=https://garam-connector.%s.svc:%d", releaseNamespace, toolRelayPort),
		"--relay-trust-configmap=" + releaseNamespace + "/garam-connector-trust",
		"--own-ranges=10.96.0.0/12,10.244.0.0/16",
	}
	if strings.Join(container.Args, " ") != strings.Join(wantArgs, " ") {
		t.Errorf("the proxy's arguments = %v, want %v", container.Args, wantArgs)
	}
	if container.Image != proxyImage {
		t.Errorf("the proxy runs %q, want %q", container.Image, proxyImage)
	}
	allowed := named[appsv1.Deployment](t, render(t, append(slices.Clone(proxyValues),
		`--set-json=toolProxy.allowedRanges=["10.30.0.7/32"]`)...), "Deployment", proxyNamespace, proxyName)
	if args := allowed.Spec.Template.Spec.Containers[0].Args; args[len(args)-1] != "--allowed-ranges=10.30.0.7/32" {
		t.Errorf("with allowedRanges the proxy's arguments = %v, want --allowed-ranges last", args)
	}

	ports := map[string]int32{}
	for _, port := range container.Ports {
		ports[port.Name] = port.ContainerPort
	}
	if fmt.Sprint(ports) != fmt.Sprintf("map[https:%d issue:%d]", proxyPort, proxyIssuePort) {
		t.Errorf("the proxy's ports = %v, want https %d and issue %d", ports, proxyPort, proxyIssuePort)
	}
	probe := container.ReadinessProbe
	if probe == nil || probe.TCPSocket == nil || probe.TCPSocket.Port.String() != httpsPort || probe.PeriodSeconds != 5 {
		t.Errorf("the proxy's readiness probe = %+v, want a TCP probe of its https port every 5 s", probe)
	}
	probe = container.LivenessProbe
	if probe == nil || probe.TCPSocket == nil || probe.TCPSocket.Port.String() != httpsPort ||
		probe.PeriodSeconds != 10 || probe.FailureThreshold != 6 {
		t.Errorf("the proxy's liveness probe = %+v, want a TCP probe of its https port, failing after a minute", probe)
	}

	service := named[corev1.Service](t, on, "Service", proxyNamespace, proxyService)
	described := make([]string, 0, len(service.Spec.Ports))
	for _, port := range service.Spec.Ports {
		described = append(described, fmt.Sprintf("%s %d>%s", port.Name, port.Port, port.TargetPort.String()))
	}
	if service.Spec.Type != corev1.ServiceTypeClusterIP ||
		service.Spec.Selector["app.kubernetes.io/name"] != "tool-proxy" ||
		strings.Join(described, ", ") != fmt.Sprintf("https 443>https, issue %d>issue", proxyIssuePort) {
		t.Errorf("the proxy's Service = %+v, want ClusterIP 443 to its https port and %d to its issue port",
			service.Spec, proxyIssuePort)
	}
}

func TestChart_CreatesTheProxysObjectsEmptyAndKeepsThem(t *testing.T) {
	on := render(t, proxyValues...)
	for _, object := range []struct{ kind, name string }{
		{secretKind, proxySigningSecret}, {secretKind, proxyServingSecret}, {"ConfigMap", proxyTrust},
	} {
		rendered := named[unstructured.Unstructured](t, on, object.kind, proxyNamespace, object.name)
		if data, found, _ := unstructured.NestedMap(rendered.Object, "data"); found || len(data) > 0 {
			t.Errorf("%s %s is rendered with data %v, which the proxy alone writes", object.kind, object.name, data)
		}
		if policy := rendered.GetAnnotations()["helm.sh/resource-policy"]; policy != "keep" {
			t.Errorf("%s %s's resource policy = %q, want keep", object.kind, object.name, policy)
		}
	}
}

func TestChart_GrantsTheProxyItsRightsAlone(t *testing.T) {
	on := render(t, proxyValues...)
	all := roles(t, on)
	want := map[string][]string{
		proxyNamespace + "/" + proxyName: {
			"secrets get [" + proxySigningSecret + " " + proxyServingSecret + "]",
			"secrets update [" + proxySigningSecret + " " + proxyServingSecret + "]",
			"configmaps get [" + proxyTrust + "]",
			"configmaps update [" + proxyTrust + "]",
		},
		credentialsNamespace + "/" + proxyName + "-credentials": {unnamedSecretGet},
		releaseNamespace + "/" + proxyName + "-pods":            {"pods get []", "configmaps get [garam-connector-trust]"},
	}
	for key, rights := range want {
		role, ok := all[key]
		if !ok {
			t.Errorf("no Role %s", key)
			continue
		}
		if got := describedRights(role.Rules); strings.Join(got, ", ") != strings.Join(rights, ", ") {
			t.Errorf("Role %s grants %v, want %v", key, got, rights)
		}
	}
	for key := range all {
		_, connectors := connectorRoles[key]
		_, managers := managerRoles[key]
		if _, ok := want[key]; !ok && !connectors && !managers && (strings.HasPrefix(key, proxyNamespace+"/") ||
			strings.HasPrefix(key, credentialsNamespace+"/")) {
			t.Errorf("Role %s is rendered in the proxy's namespaces", key)
		}
	}
	bindings := map[string]string{}
	for _, binding := range typed[rbacv1.RoleBinding](t, on, "RoleBinding") {
		for _, subject := range binding.Subjects {
			bindings[binding.Namespace+"/"+binding.RoleRef.Name] += subject.Namespace + "/" + subject.Name + " "
		}
	}
	for key := range want {
		if strings.TrimSpace(bindings[key]) != proxyNamespace+"/"+proxyName {
			t.Errorf("Role %s is bound to %q, want the proxy's ServiceAccount alone", key, bindings[key])
		}
	}
}

// TestChart_LetsADrainTakeOneProxyReplicaAtATime checks ADR 0103 decision 6: a single replica never
// blocks a drain.
func TestChart_LetsADrainTakeOneProxyReplicaAtATime(t *testing.T) {
	on := render(t, proxyValues...)
	proxy := named[appsv1.Deployment](t, on, "Deployment", proxyNamespace, proxyName)
	spec := named[policyv1.PodDisruptionBudget](t, on, "PodDisruptionBudget", proxyNamespace, proxyName).Spec
	if spec.MaxUnavailable == nil || spec.MaxUnavailable.String() != "1" || spec.MinAvailable != nil ||
		spec.Selector == nil || fmt.Sprint(spec.Selector.MatchLabels) != fmt.Sprint(proxy.Spec.Selector.MatchLabels) {
		t.Errorf("the proxy's PodDisruptionBudget = %+v, want one of its Pods unavailable at most", spec)
	}
}

func TestChart_GivesTheConnectorTheToolCatalogsNamespaceAndEachAPIAudience(t *testing.T) {
	apiAudience := func(arg string) bool { return strings.HasPrefix(arg, "--api-audience") }
	got := workspaceArgs(t, render(t, proxyValues...))
	catalogs := "--pod-tool-catalog-namespace=" + credentialsNamespace
	if !slices.Contains(got, catalogs) || slices.ContainsFunc(got, apiAudience) {
		t.Errorf("the connector's arguments = %v, want the tool catalogs' namespace and no API audience", got)
	}
	got = workspaceArgs(t, render(t, append(slices.Clone(proxyValues),
		`--set-json=toolProxy.apiAudiences=["https://kubernetes.default.svc","api"]`)...))
	want := "--api-audience=https://kubernetes.default.svc --api-audience=api"
	audiences := slices.DeleteFunc(got, func(arg string) bool { return !apiAudience(arg) })
	if strings.Join(audiences, " ") != want {
		t.Errorf("with apiAudiences the connector's arguments = %v, want one --api-audience each", audiences)
	}
}

// TestChart_GivesTheManagerTheConnectorsAPIAudiences checks the manager refuses a subject for each
// audience the connector holds a federated tool unavailable for (operator ADR 0106), and is given none
// with the proxy off, where it mounts no subject.
func TestChart_GivesTheManagerTheConnectorsAPIAudiences(t *testing.T) {
	apiAudience := func(arg string) bool { return strings.HasPrefix(arg, "--api-audience") }
	audiences := `--set-json=toolProxy.apiAudiences=["https://kubernetes.default.svc","api"]`
	on := render(t, append(slices.Clone(proxyValues), audiences)...)
	manager := slices.DeleteFunc(managerArgs(t, on), func(arg string) bool { return !apiAudience(arg) })
	connector := slices.DeleteFunc(workspaceArgs(t, on), func(arg string) bool { return !apiAudience(arg) })
	want := "--api-audience=https://kubernetes.default.svc --api-audience=api"
	if strings.Join(manager, " ") != want || !slices.Equal(manager, connector) {
		t.Errorf("the manager's API audiences = %v, want the connector's, %v", manager, connector)
	}
	off := render(t, append(slices.Clone(workspaceValues), audiences)...)
	if got := managerArgs(t, off); slices.ContainsFunc(got, apiAudience) {
		t.Errorf("with toolProxy off the manager's arguments = %v, want no API audience", got)
	}
	connector = slices.DeleteFunc(workspaceArgs(t, off), func(arg string) bool { return !apiAudience(arg) })
	if strings.Join(connector, " ") != want {
		t.Errorf("with toolProxy off the connector's API audiences = %v, want %s: a Bot's service may name none",
			connector, want)
	}
}

// connectorRoles are the connector's Roles in the proxy's namespaces (ADR 0103): its read of the roots
// the proxy publishes, by name, and of the Bots' tool catalogs.
var connectorRoles = map[string][]string{
	proxyNamespace + "/" + releaseName + "-connector-tool-proxy":          {"configmaps get [" + proxyTrust + "]"},
	credentialsNamespace + "/" + releaseName + "-connector-tool-catalogs": {"configmaps get []"},
}

func TestChart_GrantsTheConnectorItsReadsOfTheProxysRootsAndTheToolCatalogsAlone(t *testing.T) {
	all := roles(t, render(t, proxyValues...))
	for key, rights := range connectorRoles {
		role, ok := all[key]
		if !ok {
			t.Errorf("no Role %s", key)
			continue
		}
		if got := describedRights(role.Rules); strings.Join(got, ", ") != strings.Join(rights, ", ") {
			t.Errorf("Role %s grants %v, want %v", key, got, rights)
		}
	}
	for key := range roles(t, render(t, workspaceValues...)) {
		if _, ok := connectorRoles[key]; ok {
			t.Errorf("with toolProxy off the chart renders the Role %s", key)
		}
	}
}

// unnamedSecretGet is a get of any Secret of a Role's namespace, as describedRights describes it.
const unnamedSecretGet = "secrets get []"

// managerRoles are the manager's Roles in the proxy's namespaces (ADR 0105): its writes of the Bots'
// tool Secrets and catalogs, and its deletes of a removed Bot's.
var managerRoles = map[string][]string{
	managerToolCredentials: {
		unnamedSecretGet, "secrets list []", "secrets create []", "secrets update []", "secrets delete []",
		"configmaps get []", "configmaps list []", "configmaps create []", "configmaps update []",
		"configmaps delete []",
	},
}

// TestChart_GivesTheManagerItsToolRightsAndFlagOnlyWhereTheProxyIsOn checks ADR 0101 decisions 2 and
// 3: with the proxy on, the manager is given the tool credentials' namespace, its Role there, and an
// unnamed read of Secrets in each watched namespace; with it off, none of them.
func TestChart_GivesTheManagerItsToolRightsAndFlagOnlyWhereTheProxyIsOn(t *testing.T) {
	secretRights := func(role rbacv1.Role) []string {
		return slices.DeleteFunc(describedRights(role.Rules), func(r string) bool {
			return !strings.HasPrefix(r, "secrets ")
		})
	}
	flag := "--tool-credentials-namespace=" + credentialsNamespace
	on := render(t, proxyValues...)
	all := roles(t, on)
	for key, rights := range managerRoles {
		if got := describedRights(all[key].Rules); strings.Join(got, ", ") != strings.Join(rights, ", ") {
			t.Errorf("Role %s grants %v, want %v", key, got, rights)
		}
	}
	for _, namespace := range watched {
		key := namespace + "/" + releaseName + "-manager-watched"
		if got := secretRights(all[key]); strings.Join(got, ", ") != unnamedSecretGet {
			t.Errorf("with toolProxy on Role %s grants %v on Secrets, want get alone, unnamed", key, got)
		}
	}
	if got := managerArgs(t, on); !slices.Contains(got, flag) {
		t.Errorf("with toolProxy on the manager's arguments = %v, want %s", got, flag)
	}

	off := render(t, workspaceValues...)
	all = roles(t, off)
	for key := range managerRoles {
		if _, ok := all[key]; ok {
			t.Errorf("with toolProxy off the chart renders the Role %s", key)
		}
	}
	for _, namespace := range watched {
		key := namespace + "/" + releaseName + "-manager-watched"
		if got := secretRights(all[key]); len(got) != 0 {
			t.Errorf("with toolProxy off Role %s grants %v on Secrets, want none", key, got)
		}
	}
	if got := managerArgs(t, off); slices.ContainsFunc(got, func(arg string) bool {
		return strings.HasPrefix(arg, "--tool-credentials-namespace")
	}) {
		t.Errorf("with toolProxy off the manager's arguments = %v, want no tool credentials' namespace", got)
	}
}

// TestChart_GivesNoProgramButTheProxyARightInItsNamespaces checks what ADRs 0101, 0103 and 0105 hold:
// with the proxy on, its keys and roots lie in its namespace and the tool credentials in theirs, so no
// Role but the proxy's own, the connector's reads and the manager's writes is rendered in either, every
// RoleBinding there binds each of those to its own program's ServiceAccount alone, and no Role in the
// release namespace lets a workload be made there, which could run as the connector and take its
// credential.
func TestChart_GivesNoProgramButTheProxyARightInItsNamespaces(t *testing.T) {
	proxySA := rbacv1.Subject{Kind: "ServiceAccount", Name: proxyName, Namespace: proxyNamespace}
	connectorSA := rbacv1.Subject{Kind: "ServiceAccount", Name: releaseName + "-connector", Namespace: releaseNamespace}
	managerSA := rbacv1.Subject{Kind: rbacv1.ServiceAccountKind, Name: releaseName + "-manager",
		Namespace: releaseNamespace}
	allowed := map[string]rbacv1.Subject{
		proxyNamespace + "/" + proxyName:                        proxySA,
		credentialsNamespace + "/" + proxyName + "-credentials": proxySA,
	}
	for key := range connectorRoles {
		allowed[key] = connectorSA
	}
	for key := range managerRoles {
		allowed[key] = managerSA
	}
	inProxys := func(namespace string) bool { return namespace == proxyNamespace || namespace == credentialsNamespace }
	for name, args := range valueSets {
		if !slices.Contains(args, "--set=toolProxy.enabled=true") {
			continue
		}
		t.Run(name, func(t *testing.T) {
			rendered := render(t, args...)
			all := roles(t, rendered)
			for _, binding := range typed[rbacv1.RoleBinding](t, rendered, "RoleBinding") {
				if !inProxys(binding.Namespace) {
					continue
				}
				key := binding.Namespace + "/" + binding.RoleRef.Name
				subject, ok := allowed[key]
				_, chartRole := all[key]
				if binding.RoleRef.Kind != kindRole || !ok || !chartRole ||
					len(binding.Subjects) != 1 || binding.Subjects[0] != subject {
					t.Errorf("RoleBinding %s/%s binds %+v to %+v, want a Role of the chart's to its own program alone",
						binding.Namespace, binding.Name, binding.RoleRef, binding.Subjects)
				}
			}
			for key, role := range all {
				if _, ok := allowed[key]; inProxys(role.Namespace) && !ok {
					t.Errorf("Role %s grants %v in the proxy's namespaces", key, describedRights(role.Rules))
				}
				for _, rule := range role.Rules {
					made := slices.ContainsFunc(rule.Resources, func(resource string) bool {
						return slices.Contains(workloads, resource)
					})
					if role.Namespace == releaseNamespace && made && slices.ContainsFunc(rule.Verbs, func(verb string) bool {
						return !slices.Contains(readVerbs, verb)
					}) {
						t.Errorf("Role %s grants %v on %v in the release namespace", key, rule.Verbs, rule.Resources)
					}
				}
			}
		})
	}
}

// proxyPeer is the egress rule to the proxy's Pods at its tool surface's port, as egress describes it.
var proxyPeer = fmt.Sprintf(
	"map[kubernetes.io/metadata.name:%s]/map[app.kubernetes.io/instance:%s app.kubernetes.io/name:tool-proxy] TCP/%d",
	proxyNamespace, releaseName, proxyPort)

func TestChart_AdmitsTheConnectorAndThePodWorkspacesToTheProxyAlone(t *testing.T) {
	on := render(t, proxyValues...)
	proxy := policy(t, on, "tool-proxy")
	if proxy.Namespace != proxyNamespace {
		t.Errorf("the proxy's NetworkPolicy is in %s, want %s", proxy.Namespace, proxyNamespace)
	}
	if len(proxy.Spec.Ingress) != 2 {
		t.Fatalf("the proxy admits %d ingress rules, want the connector's and the workspaces'", len(proxy.Spec.Ingress))
	}
	for i, port := range []int{proxyIssuePort, proxyPort} {
		rule := proxy.Spec.Ingress[i]
		if len(rule.Ports) != 1 || rule.Ports[0].Port.IntValue() != port || len(rule.From) != 1 {
			t.Fatalf("the proxy's rule %d = %+v, want one peer on %d alone", i, rule, port)
		}
	}
	connectorPeer, workspacePeer := proxy.Spec.Ingress[0].From[0], proxy.Spec.Ingress[1].From[0]
	if connectorPeer.NamespaceSelector == nil || connectorPeer.PodSelector == nil ||
		connectorPeer.NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"] != releaseNamespace ||
		connectorPeer.PodSelector.MatchLabels["app.kubernetes.io/name"] != "connector" {
		t.Errorf("the proxy's issue surface admits %+v, want the connector's Pods", connectorPeer)
	}
	if workspacePeer.NamespaceSelector == nil || workspacePeer.PodSelector == nil ||
		workspacePeer.NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"] != workspaceNamespace ||
		fmt.Sprint(workspacePeer.PodSelector.MatchExpressions) != everyWorkspacePod {
		t.Errorf("the proxy's tool surface admits %+v, want the workspace namespace's workspace Pods", workspacePeer)
	}
	wantEgress := []string{relayPeer, anyAddressOn443, anyIPv6AddressOn443, dnsEgress, apiEgress}
	if got := egress(proxy.Spec.Egress); strings.Join(got, "; ") != strings.Join(wantEgress, "; ") {
		t.Errorf("the proxy's egress = %v, want %v", got, wantEgress)
	}

	peer := named[networkingv1.NetworkPolicy](t, on, "NetworkPolicy", workspaceNamespace,
		releaseName+"-workspaces-tool-proxy")
	if fmt.Sprint(peer.Spec.PolicyTypes) != "[Egress]" {
		t.Errorf("the workspaces' peer rule governs %v, want [Egress] alone, so it narrows no ingress", peer.Spec.PolicyTypes)
	}
	if fmt.Sprint(peer.Spec.PodSelector.MatchExpressions) != everyWorkspacePod ||
		len(peer.Spec.PodSelector.MatchLabels) != 0 {
		t.Errorf("the workspaces' peer rule selects %+v, want every workspace Pod", peer.Spec.PodSelector)
	}
	if got := egress(peer.Spec.Egress); strings.Join(got, "; ") != proxyPeer {
		t.Errorf("the workspaces' peer rule admits %v, want %s alone", got, proxyPeer)
	}
}

// proxyOverlapRefusal is the chart's refusal of a proxy namespace another's is.
const proxyOverlapRefusal = "is the release namespace, a watched one or the workspace namespace"

// credentialsOverlapRefusal is the chart's refusal of a tool credentials' namespace another's is.
const credentialsOverlapRefusal = "is the proxy's namespace, the release namespace, a watched one or the " +
	"workspace namespace"

func TestChart_RefusesAnIncompleteToolProxy(t *testing.T) {
	if _, err := template(t, proxyValues...); err != nil {
		t.Fatalf("control: helm template with the proxy on: %v", err)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		withoutWorkspaces: {
			[]string{"--set=toolProxy.enabled=true", "--set=images.toolProxy=" + proxyImage},
			"toolProxy.enabled needs the bots' workspaces",
		},
		"beside another Pod tool proxy URL": {
			[]string{"--set=workspaces.pod.toolProxyURL=https://tools.example"},
			"workspaces.pod.toolProxyURL is set where toolProxy is enabled",
		},
		"without the cluster's own ranges": {
			[]string{"--set-json=toolProxy.ownRanges=[]"},
			"toolProxy.ownRanges is required",
		},
		"without the tools' egress": {
			[]string{"--set-json=toolProxy.egress=[]"},
			"toolProxy.egress is required",
		},
		"with an image not pinned by digest": {
			[]string{"--set=images.toolProxy=example.com/garam/bot/operator-tool-proxy:0123456789ab"},
			"must be <repository>:<tag>@sha256:<digest>",
		},
		"beside a connector of another release": {
			[]string{"--set=images.toolProxy=example.com/garam/bot/operator-tool-proxy:abcdefabcdef@sha256:" +
				strings.Repeat("7", 64)},
			"the connector and the tool proxy are upgraded together",
		},
		"without its namespace": {
			[]string{"--set=toolProxy.namespace="},
			"toolProxy.namespace is required",
		},
		"in the release namespace": {
			[]string{"--set=toolProxy.namespace=" + releaseNamespace},
			proxyOverlapRefusal,
		},
		"in a watched namespace": {
			[]string{"--set=toolProxy.namespace=game-team"},
			proxyOverlapRefusal,
		},
		"in the workspace namespace": {
			[]string{"--set=toolProxy.namespace=" + workspaceNamespace},
			proxyOverlapRefusal,
		},
		"without its credentials' namespace": {
			[]string{"--set=toolProxy.credentialsNamespace="},
			"toolProxy.credentialsNamespace is required",
		},
		"with its credentials in its own namespace": {
			[]string{"--set=toolProxy.credentialsNamespace=" + proxyNamespace},
			credentialsOverlapRefusal,
		},
		"with its credentials in the release namespace": {
			[]string{"--set=toolProxy.credentialsNamespace=" + releaseNamespace},
			credentialsOverlapRefusal,
		},
		"with its credentials in a watched namespace": {
			[]string{"--set=toolProxy.credentialsNamespace=game-team"},
			credentialsOverlapRefusal,
		},
		"with its credentials in the workspace namespace": {
			[]string{"--set=toolProxy.credentialsNamespace=" + workspaceNamespace},
			credentialsOverlapRefusal,
		},
		"where NetworkPolicy is not enforced": {
			[]string{"--set=workspaces.pod.enforcesNetworkPolicy=false"},
			"toolProxy.enabled needs workspaces.pod.enforcesNetworkPolicy",
		},
	} {
		t.Run(name, func(t *testing.T) {
			args := append(slices.Clone(proxyValues), c.args...)
			if name == withoutWorkspaces {
				args = c.args
			}
			_, err := template(t, args...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("helm template = %v, want %q", err, c.want)
			}
		})
	}
}

// proxyIssuePeer is the egress rule to the proxy's Pods at its issue surface's port, as egress describes
// it.
var proxyIssuePeer = fmt.Sprintf(
	"map[kubernetes.io/metadata.name:%s]/map[app.kubernetes.io/instance:%s app.kubernetes.io/name:tool-proxy] TCP/%d",
	proxyNamespace, releaseName, proxyIssuePort)

func TestChart_GivesTheConnectorACredentialOfTheProxysAudienceAndAWayToItsIssueSurfaceAlone(t *testing.T) {
	on := render(t, proxyValues...)
	pod := named[appsv1.Deployment](t, on, "Deployment", releaseNamespace, releaseName+"-connector").Spec.Template.Spec
	var projected *corev1.ProjectedVolumeSource
	for _, volume := range pod.Volumes {
		if volume.Name == proxyCredential {
			projected = volume.Projected
		}
	}
	if projected == nil || len(projected.Sources) != 1 || projected.Sources[0].ServiceAccountToken == nil {
		t.Fatalf("the connector's tool proxy credential = %+v, want one projected ServiceAccount token", projected)
	}
	token := projected.Sources[0].ServiceAccountToken
	if token.Audience != "garam-tool-proxy" || token.Path != "token" ||
		token.ExpirationSeconds == nil || *token.ExpirationSeconds != 600 {
		t.Errorf("the connector's tool proxy credential = %+v, want the audience garam-tool-proxy for 600 s", token)
	}
	if !slices.ContainsFunc(pod.Containers[0].VolumeMounts, func(m corev1.VolumeMount) bool {
		return m.Name == proxyCredential && m.MountPath == proxyCredentialPath && m.ReadOnly
	}) {
		t.Errorf("the credential is not mounted read-only at %s: %+v", proxyCredentialPath, pod.Containers[0].VolumeMounts)
	}
	if got := egress(policy(t, on, "connector").Spec.Egress); !slices.Contains(got, proxyIssuePeer) ||
		slices.Contains(got, proxyPeer) {
		t.Errorf("the connector's egress = %v, want the proxy's issue surface and not its tool surface", got)
	}

	off := render(t, workspaceValues...)
	offPod := named[appsv1.Deployment](t, off, "Deployment", releaseNamespace, releaseName+"-connector").Spec.Template.Spec
	if slices.ContainsFunc(offPod.Volumes, func(v corev1.Volume) bool { return v.Name == proxyCredential }) {
		t.Errorf("with toolProxy off the connector holds a credential of the proxy's audience")
	}
	if got := egress(policy(t, off, "connector").Spec.Egress); slices.ContainsFunc(got, func(rule string) bool {
		return strings.Contains(rule, "tool-proxy")
	}) {
		t.Errorf("with toolProxy off the connector's egress = %v, want no way to a proxy", got)
	}
}

// workloads are the resources a Pod is made through.
var workloads = []string{
	string(corev1.ResourcePods), "deployments", "statefulsets", "daemonsets", "replicasets", "jobs", "cronjobs",
}

const (
	// sandboxEgressProxy is the egress gateway's forward proxy of sandboxProxyValues.
	sandboxEgressProxy = "http://10.77.255.1:3128"
	// sandboxNodes is the nodes' range of sandboxProxyValues.
	sandboxNodes = "10.0.0.0/16"
)

// sandboxProxyValues give the agent-sandbox place the chart's tool proxy (operator ADR 0123): proxyValues
// with the place on and no tool proxy URL of its own, with the egress gateway's proxy and the nodes' range.
var sandboxProxyValues = append(slices.Clone(proxyValues),
	"--set=workspaces.provider=agent-sandbox",
	"--set=workspaces.agentSandbox.namespace="+sandboxNamespace,
	"--set=workspaces.agentSandbox.runtimeClass="+sandboxRuntimeClass,
	"--set=workspaces.agentSandbox.egressLLMURL=https://gateway.sandbox.example",
	"--set=workspaces.agentSandbox.egressProxyURL="+sandboxEgressProxy,
	"--set=workspaces.agentSandbox.toolProxyNodes.cidr="+sandboxNodes)

func TestChart_GivesTheAgentSandboxPlaceTheChartsToolProxyAndItsEgressProxy(t *testing.T) {
	on := render(t, sandboxProxyValues...)
	args := workspaceArgs(t, on)
	for _, want := range []string{
		"--agent-sandbox-tool-proxy-url=https://" + proxyService + "." + proxyNamespace + ".svc",
		"--agent-sandbox-egress-proxy-url=" + sandboxEgressProxy,
	} {
		if !slices.Contains(args, want) {
			t.Errorf("the connector's arguments = %v, want %s", args, want)
		}
	}
}

func TestChart_AdmitsTheNodesToTheProxyForTheAgentSandboxPlace(t *testing.T) {
	proxy := policy(t, render(t, sandboxProxyValues...), "tool-proxy")
	if len(proxy.Spec.Ingress) != 3 {
		t.Fatalf("the proxy admits %d ingress rules, want the connector's, the workspaces' and the nodes'",
			len(proxy.Spec.Ingress))
	}
	rule := proxy.Spec.Ingress[2]
	if len(rule.From) != 1 || rule.From[0].IPBlock == nil || rule.From[0].IPBlock.CIDR != sandboxNodes ||
		len(rule.Ports) != 1 || rule.Ports[0].Port.IntValue() != proxyPort {
		t.Errorf("the proxy's node rule = %+v, want %s on port %d alone", rule, sandboxNodes, proxyPort)
	}

	// nodeAPI.cidr is the nodes' range where toolProxyNodes names none.
	args := append(slices.DeleteFunc(slices.Clone(sandboxProxyValues), func(arg string) bool {
		return strings.HasPrefix(arg, "--set=workspaces.agentSandbox.toolProxyNodes.")
	}), "--set=workspaces.agentSandbox.nodeAPI.cidr=192.168.0.0/24")
	proxy = policy(t, render(t, args...), "tool-proxy")
	if len(proxy.Spec.Ingress) != 3 || proxy.Spec.Ingress[2].From[0].IPBlock.CIDR != "192.168.0.0/24" {
		t.Errorf("the proxy's ingress = %+v, want the nodeAPI range as the nodes'", proxy.Spec.Ingress)
	}
}

func TestChart_AdmitsTheHostAndRemoteNodeEntitiesWhereCiliumNamesTheNodes(t *testing.T) {
	args := append(slices.DeleteFunc(slices.Clone(sandboxProxyValues), func(arg string) bool {
		return strings.HasPrefix(arg, "--set=workspaces.agentSandbox.toolProxyNodes.")
	}), "--set=workspaces.agentSandbox.toolProxyNodes.cilium=true")
	on := render(t, args...)
	if proxy := policy(t, on, "tool-proxy"); len(proxy.Spec.Ingress) != 2 {
		t.Errorf("the proxy's NetworkPolicy admits %d ingress rules, want no node range beside Cilium's entities",
			len(proxy.Spec.Ingress))
	}
	var found []unstructured.Unstructured
	for _, object := range on {
		if object.GetKind() == "CiliumNetworkPolicy" {
			found = append(found, object)
		}
	}
	if len(found) != 1 || found[0].GetNamespace() != proxyNamespace {
		t.Fatalf("%d CiliumNetworkPolicies rendered, want one in %s", len(found), proxyNamespace)
	}
	ingress, _, _ := unstructured.NestedSlice(found[0].Object, "spec", "ingress")
	const want = "[map[fromEntities:[host remote-node] toPorts:[map[ports:[map[port:8443 protocol:TCP]]]]]]"
	if got := fmt.Sprint(ingress); got != want {
		t.Errorf("the CiliumNetworkPolicy's ingress = %s, want the host and remote-node entities on %d", got, proxyPort)
	}
}

func TestChart_OpensNothingToTheNodesForAToolProxyURLOfTheOperators(t *testing.T) {
	args := append(slices.Clone(sandboxProxyValues),
		"--set=workspaces.agentSandbox.toolProxyURL=https://tools.sandbox.example")
	on := render(t, args...)
	if proxy := policy(t, on, "tool-proxy"); len(proxy.Spec.Ingress) != 2 {
		t.Errorf("the proxy admits %d ingress rules, want the connector's and the workspaces' alone", len(proxy.Spec.Ingress))
	}
	if got := workspaceArgs(t, on); !slices.Contains(got, "--agent-sandbox-tool-proxy-url=https://tools.sandbox.example") {
		t.Errorf("the connector's arguments = %v, want the operator's tool proxy URL", got)
	}
}

func TestChart_RefusesTheAgentSandboxPlaceTheChartsToolProxyWithoutItsWay(t *testing.T) {
	if _, err := template(t, sandboxProxyValues...); err != nil {
		t.Fatalf("control: helm template: %v", err)
	}
	for name, c := range map[string]struct {
		args []string
		want string
	}{
		"without the egress gateway's proxy": {
			[]string{"--set=workspaces.agentSandbox.egressProxyURL="},
			"workspaces.agentSandbox.egressProxyURL is required",
		},
		"without the nodes' range": {
			[]string{"--set=workspaces.agentSandbox.toolProxyNodes.cidr="},
			"workspaces.agentSandbox.toolProxyNodes.cidr or .cilium",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := template(t, append(slices.Clone(sandboxProxyValues), c.args...)...)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("helm template = %v, want %q", err, c.want)
			}
		})
	}
}

// relayPeer is the proxy's egress to the connector, on the task tools' port alone.
var relayPeer = fmt.Sprintf("map[kubernetes.io/metadata.name:%s]/map[app.kubernetes.io/instance:%s "+
	"app.kubernetes.io/name:connector] TCP/%d", releaseNamespace, releaseName, toolRelayPort)

// TestChart_OpensTheTaskToolsRelayFromTheProxyToTheConnectorAlone checks the one way the task tools add:
// the proxy reaches the connector on their port, and no workspace does.
func TestChart_OpensTheTaskToolsRelayFromTheProxyToTheConnectorAlone(t *testing.T) {
	on := render(t, proxyValues...)
	connector := named[appsv1.Deployment](t, on, "Deployment", releaseNamespace, releaseName+"-connector")
	relayAddress := fmt.Sprintf("--tool-relay-address=:%d", toolRelayPort)
	if args := connector.Spec.Template.Spec.Containers[0].Args; !slices.Contains(args, relayAddress) {
		t.Errorf("the connector's arguments = %v, want its relay address", args)
	}
	var admitted []string
	for _, rule := range policy(t, on, "connector").Spec.Ingress {
		for _, port := range rule.Ports {
			if port.Port.IntValue() != toolRelayPort {
				continue
			}
			for _, peer := range rule.From {
				admitted = append(admitted, peer.NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"]+"/"+
					peer.PodSelector.MatchLabels["app.kubernetes.io/name"])
			}
			if len(rule.Ports) != 1 {
				t.Errorf("the relay's rule admits %+v, want its port alone", rule.Ports)
			}
		}
	}
	if fmt.Sprint(admitted) != "["+proxyNamespace+"/tool-proxy]" {
		t.Errorf("the connector admits %v on the relay port, want the tool proxy's Pods alone", admitted)
	}
	service := named[corev1.Service](t, on, "Service", releaseNamespace, "garam-connector")
	if !slices.ContainsFunc(service.Spec.Ports, func(p corev1.ServicePort) bool { return p.Port == toolRelayPort }) {
		t.Errorf("the connector's Service = %+v, want the relay port", service.Spec.Ports)
	}

	for name, values := range map[string][]string{
		"with toolProxy off": workspaceValues,
		"with garam off":     append(slices.Clone(garamOffValues), proxyValues...),
	} {
		off := render(t, values...)
		for _, deployment := range typed[appsv1.Deployment](t, off, "Deployment") {
			for _, arg := range deployment.Spec.Template.Spec.Containers[0].Args {
				if strings.Contains(arg, "relay") {
					t.Errorf("%s, %s is given %s", name, deployment.Name, arg)
				}
			}
		}
		for _, p := range typed[networkingv1.NetworkPolicy](t, off, "NetworkPolicy") {
			if rules := fmt.Sprint(p.Spec.Ingress, p.Spec.Egress); strings.Contains(rules, fmt.Sprint(toolRelayPort)) {
				t.Errorf("%s, NetworkPolicy %s opens the relay port", name, p.Name)
			}
		}
	}
}

// The task routes are at garam's issuer identifier, which may be another address than garamURL's.
func TestChart_OpensTheIssuersAddressWhereItIsNotTheOneGaramURLIsReachedAt(t *testing.T) {
	egress := func(t *testing.T, values ...string) []string {
		t.Helper()
		var opened []string
		on := render(t, append(slices.Clone(proxyValues), values...)...)
		for _, rule := range policy(t, on, "connector").Spec.Egress {
			for _, peer := range rule.To {
				if peer.IPBlock == nil {
					continue
				}
				for _, port := range rule.Ports {
					opened = append(opened, fmt.Sprintf("%s:%d", peer.IPBlock.CIDR, port.Port.IntValue()))
				}
			}
		}
		return opened
	}
	narrowed := "--set=connector.garamEgressCIDR=192.0.2.1/32"

	if got := egress(t, narrowed); slices.Contains(got, "192.0.2.2/32:443") {
		t.Fatalf("control: the connector's egress = %v", got)
	}
	got := egress(t, narrowed, "--set=connector.garamAPIEgressCIDR=192.0.2.2/32")
	if !slices.Contains(got, "192.0.2.2/32:443") || !slices.Contains(got, "192.0.2.1/32:443") {
		t.Errorf("the connector's egress = %v, want garamURL's range and the issuer's", got)
	}
	got = egress(t, narrowed, "--set=connector.garamAudience=https://garam.example:8443/api")
	if !slices.Contains(got, "192.0.2.1/32:8443") {
		t.Errorf("the connector's egress = %v, want the issuer's port", got)
	}
}
