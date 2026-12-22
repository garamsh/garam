//go:build chart

package chart

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
)

// brokerValues serve the token broker to the egress gateway, on the host's network of the nodes'
// CIDR, beside the agent-sandbox place (garam root ADR-0344).
var brokerValues = append(slices.Clone(sandboxWorkspaceValues), brokerSender, brokerCANamespaces)

// brokerSender is the egress gateway as a token broker sender, by its nodes' CIDR.
const brokerSender = `--set-json=connector.tokenBroker.senders=` +
	`[{"namespace":"egress-gateway","serviceAccount":"sluice","cidr":"10.0.0.0/16"}]`

// brokerCANamespaces names the gateway's namespace, which the chart takes from the operator.
const brokerCANamespaces = `--set-json=connector.tokenBroker.caNamespaces=["egress-gateway"]`

// With connector.tokenBroker.senders the connector serves the token broker: it is told the senders and
// the audience, given the one cluster right of creating a TokenReview beside the definitions read, admits
// each sender on the bot token port, and the chart renders the gateway's --token-broker value beside the
// Service it names. Without senders it renders none of them.
func TestChart_ServesTheTokenBrokerToItsSendersAlone(t *testing.T) {
	objects := render(t, brokerValues...)

	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	args := connector.Spec.Template.Spec.Containers[0].Args
	for _, want := range []string{
		"--token-broker-senders=egress-gateway/sluice", "--token-broker-audience=garam-token-broker",
	} {
		if !slices.Contains(args, want) {
			t.Errorf("the connector's arguments = %q, want %s", args, want)
		}
	}

	name := releaseName + "-connector-token-review"
	// The routes read comes with the broker: the connector binds each service of a Bot by the route of its
	// name, and reads none without the right (bot ADR 0108).
	routes := releaseName + "-connector-routes"
	ownRoles := []string{
		"ClusterRole " + name, "ClusterRoleBinding " + name, "ClusterRole " + routes, "ClusterRoleBinding " + routes,
	}
	found := beyondDefinitionsRead(objects)
	slices.Sort(found)
	slices.Sort(ownRoles)
	if !slices.Equal(found, ownRoles) {
		t.Fatalf("the cluster rights rendered = %q, want the TokenReview and routes ClusterRoles and their bindings", found)
	}
	role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", name)
	want := []rbacv1.PolicyRule{{
		APIGroups: []string{"authentication.k8s.io"}, Resources: []string{"tokenreviews"}, Verbs: []string{verbCreate},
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

	policy := named[networkingv1.NetworkPolicy](t, objects, "NetworkPolicy", releaseNamespace, releaseName+"-connector")
	admitted := false
	for _, rule := range policy.Spec.Ingress {
		if len(rule.From) == 1 && rule.From[0].IPBlock != nil && rule.From[0].IPBlock.CIDR == "10.0.0.0/16" {
			admitted = len(rule.Ports) == 1 && rule.Ports[0].Port.IntValue() == 8443
		}
	}
	if !admitted {
		t.Errorf("the connector's ingress = %+v, want the sender's CIDR on the bot token port alone", policy.Spec.Ingress)
	}

	service := named[corev1.Service](t, objects, "Service", releaseNamespace, "garam-connector")
	if service.Spec.Type != corev1.ServiceTypeClusterIP || len(service.Spec.Ports) != 1 ||
		service.Spec.Ports[0].Port != 8443 {
		t.Errorf("the connector's Service = %+v, want a ClusterIP on the bot token port", service.Spec)
	}
	broker := named[corev1.ConfigMap](t, objects, "ConfigMap", releaseNamespace, releaseName+"-token-broker")
	if got := broker.Data["token-broker"]; got != "dns:///garam-connector."+releaseNamespace+".svc:8443" {
		t.Errorf("the gateway's --token-broker = %q, want the connector's Service and port", got)
	}
	if broker.Data["audience"] != "garam-token-broker" || broker.Data["trust-configmap"] != "garam-connector-trust" {
		t.Errorf("the token broker ConfigMap = %v, want the audience and the trust ConfigMap", broker.Data)
	}

	// Control: without senders the chart renders no broker, no right and no inbound path for one.
	without := render(t, sandboxWorkspaceValues...)
	if found := beyondDefinitionsRead(without); len(found) > 0 {
		t.Errorf("without senders the chart renders %q, want no cluster right", found)
	}
	for _, object := range without {
		if object.GetName() == releaseName+"-token-broker" {
			t.Errorf("without senders the chart renders %s %s", object.GetKind(), object.GetName())
		}
	}
	connector = named[appsv1.Deployment](t, without, "Deployment", releaseNamespace, releaseName+"-connector")
	for _, arg := range connector.Spec.Template.Spec.Containers[0].Args {
		if strings.HasPrefix(arg, "--token-broker") {
			t.Errorf("without senders the connector is given %s", arg)
		}
	}
}

// A sender of the gateway's Pods, rather than its nodes, is admitted by its namespace and labels, with the
// copy of the connector's serving certificates in that namespace.
func TestChart_AdmitsATokenBrokerSenderByItsPodsLabels(t *testing.T) {
	objects := render(t, append(slices.Clone(sandboxWorkspaceValues), `--set-json=connector.tokenBroker.senders=`+
		`[{"namespace":"egress","serviceAccount":"sluice","podLabels":{"app":"sluice"}}]`,
		`--set-json=connector.tokenBroker.caNamespaces=["egress"]`)...)
	policy := named[networkingv1.NetworkPolicy](t, objects, "NetworkPolicy", releaseNamespace, releaseName+"-connector")
	for _, rule := range policy.Spec.Ingress {
		peer := rule.From[0]
		if peer.PodSelector != nil && peer.PodSelector.MatchLabels["app"] == "sluice" &&
			peer.NamespaceSelector.MatchLabels["kubernetes.io/metadata.name"] == "egress" {
			return
		}
	}
	t.Errorf("the connector's ingress = %+v, want the sender's Pods", policy.Spec.Ingress)
}

// The chart refuses senders it cannot serve: with garam off, without the agent-sandbox place, and an
// entry that names no Pods and no CIDR.
func TestChart_RefusesTokenBrokerSendersItCannotServe(t *testing.T) {
	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"with garam off": {
			append(append(slices.Clone(garamOffValues), sandboxWorkspaceValues...), brokerSender), "needs garam on",
		},
		"no agent-sandbox place": {
			append(slices.Clone(workspaceValues), brokerSender), "needs workspaces.agentSandbox.namespace",
		},
		"no Pods and no CIDR": {append(slices.Clone(sandboxWorkspaceValues), `--set-json=connector.tokenBroker.senders=`+
			`[{"namespace":"egress-gateway","serviceAccount":"sluice"}]`), "needs podLabels or cidr"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, test.args...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("helm template = %v, want refused: %s", err, test.want)
			}
		})
	}
}

// gatewayNamespace is the namespace the tests give connector.tokenBroker.caNamespaces: the chart has no default.
const gatewayNamespace = "egress-gateway"

// The connector writes its serving certificates to <release>-token-broker in the gateway's namespace too,
// where the gateway mounts them (garam#3131): the chart renders that ConfigMap
// there and tells the connector of it, and gives it get and update on that ConfigMap alone there. Without
// caNamespaces it renders none of it.
func TestChart_WritesTheTokenBrokerCAInTheGatewaysNamespaceAlone(t *testing.T) {
	objects := render(t, brokerValues...)
	broker := releaseName + "-token-broker"

	connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
	args := connector.Spec.Template.Spec.Containers[0].Args
	for _, want := range []string{
		"--token-broker-ca-namespaces=" + gatewayNamespace, "--token-broker-ca-configmap=" + broker,
	} {
		if !slices.Contains(args, want) {
			t.Errorf("the connector's arguments = %q, want %s", args, want)
		}
	}

	copied := named[corev1.ConfigMap](t, objects, "ConfigMap", gatewayNamespace, broker)
	want := map[string]string{
		"token-broker": "dns:///garam-connector." + releaseNamespace + ".svc:8443", "audience": "garam-token-broker",
	}
	if !reflect.DeepEqual(copied.Data, want) {
		t.Errorf("the gateway's token broker ConfigMap = %v, want %v and no ca.crt, which the connector writes",
			copied.Data, want)
	}

	name := releaseName + "-connector-token-broker-ca"
	there := map[string]rbacv1.Role{}
	for key, role := range roles(t, objects) {
		if role.Namespace == gatewayNamespace {
			there[key] = role
		}
	}
	role, ok := there[gatewayNamespace+"/"+name]
	if !ok || len(there) != 1 {
		t.Fatalf("the Roles in %s = %v, want %s alone", gatewayNamespace, slices.Collect(maps.Keys(there)), name)
	}
	rules := []rbacv1.PolicyRule{{
		APIGroups: []string{""}, Resources: []string{"configmaps"}, ResourceNames: []string{broker},
		Verbs: []string{verbGet, verbUpdate},
	}}
	if !reflect.DeepEqual(role.Rules, rules) {
		t.Errorf("the connector's Role in %s grants %+v, want %+v", gatewayNamespace, role.Rules, rules)
	}
	binding := named[rbacv1.RoleBinding](t, objects, "RoleBinding", gatewayNamespace, name)
	if binding.RoleRef.Kind != kindRole || binding.RoleRef.Name != name || len(binding.Subjects) != 1 ||
		binding.Subjects[0].Name != releaseName+"-connector" || binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the RoleBinding binds %s %s to %+v, want %s to the connector's ServiceAccount alone",
			binding.RoleRef.Kind, binding.RoleRef.Name, binding.Subjects, name)
	}

	// Control: without caNamespaces, which is the default, nothing of the copy is rendered or passed.
	without := render(t, append(slices.Clone(sandboxWorkspaceValues), brokerSender)...)
	for _, object := range without {
		if object.GetNamespace() == gatewayNamespace {
			t.Errorf("without caNamespaces the chart renders %s %s in %s", object.GetKind(), object.GetName(),
				gatewayNamespace)
		}
	}
	connector = named[appsv1.Deployment](t, without, "Deployment", releaseNamespace, releaseName+"-connector")
	for _, arg := range connector.Spec.Template.Spec.Containers[0].Args {
		if strings.HasPrefix(arg, "--token-broker-ca") {
			t.Errorf("without caNamespaces the connector is given %s", arg)
		}
	}
}

// The chart refuses a copy no gateway mounts: in the release namespace, whose gateway reads the trust
// ConfigMap itself, and in a namespace no sender is in.
func TestChart_RefusesATokenBrokerCANamespaceNoGatewayMounts(t *testing.T) {
	for name, test := range map[string]struct {
		namespace, want string
	}{
		"the release namespace": {releaseNamespace, "holds the release namespace"},
		"no sender there":       {"egress", "where no connector.tokenBroker.senders gateway is"},
	} {
		t.Run(name, func(t *testing.T) {
			args := append(slices.Clone(brokerValues), "--set-json=connector.tokenBroker.caNamespaces=[\""+test.namespace+"\"]")
			if _, err := template(t, args...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("helm template = %v, want refused: %s", err, test.want)
			}
		})
	}
}

// brokerServices names one connection the broker exchanges for itself (bot ADR 0107).
const brokerServices = `--set-json=connector.tokenBroker.services=` +
	`{"garam":{"audience":"https://api.garam.example","scope":["pages:read"],"hosts":["api.garam.example"],` +
	`"header":{"name":"Authorization","scheme":"DPoP"}}}`

// workloadVolume is the volume the connector proves its workload by, and its mount.
func workloadVolume(t *testing.T, connector appsv1.Deployment) (corev1.Volume, corev1.VolumeMount) {
	t.Helper()
	var volume corev1.Volume
	var mount corev1.VolumeMount
	for _, v := range connector.Spec.Template.Spec.Volumes {
		if v.Name == workloadIdentityVolume {
			volume = v
		}
	}
	for _, m := range connector.Spec.Template.Spec.Containers[0].VolumeMounts {
		if m.Name == workloadIdentityVolume {
			mount = m
		}
	}
	if volume.Name == "" || mount.Name == "" {
		t.Fatalf("the connector holds volume %+v and mount %+v of its workload identity, want both", volume, mount)
	}
	return volume, mount
}

// With connector.tokenBroker.services the connector proves its workload to garam by a projected ServiceAccount
// token of garam's token URL by default, and by a SPIFFE SVID where the chart is told so.
func TestChart_ProvesTheWorkloadByEitherMethod(t *testing.T) {
	t.Run("a projected ServiceAccount token", func(t *testing.T) {
		objects := render(t, append(slices.Clone(brokerValues), brokerServices,
			`--set=connector.workloadIdentity.audience=https://garam.example/oauth/token`)...)
		connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
		args := connector.Spec.Template.Spec.Containers[0].Args
		for _, want := range []string{"--workload-proof=kubernetes",
			"--workload-proof-file=/var/run/secrets/garam/workload-identity/token"} {
			if !slices.Contains(args, want) {
				t.Errorf("the connector's arguments = %q, want %s", args, want)
			}
		}
		if !slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--token-broker-services={") }) {
			t.Errorf("the connector's arguments = %q, want --token-broker-services", args)
		}
		volume, _ := workloadVolume(t, connector)
		sources := volume.Projected.Sources
		if len(sources) != 1 || sources[0].ServiceAccountToken == nil ||
			sources[0].ServiceAccountToken.Audience != "https://garam.example/oauth/token" {
			t.Errorf("the workload identity volume = %+v, want a projected token of garam's token URL", volume)
		}
	})
	t.Run("a SPIFFE SVID", func(t *testing.T) {
		objects := render(t, append(slices.Clone(brokerValues), brokerServices,
			`--set=connector.workloadIdentity.method=spiffe`,
			`--set-json=connector.workloadIdentity.spiffe.volume={"csi":{"driver":"csi.spiffe.io","readOnly":true}}`)...)
		connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
		args := connector.Spec.Template.Spec.Containers[0].Args
		for _, want := range []string{"--workload-proof=spiffe", "--workload-proof-file=/run/spiffe/jwt_svid.token",
			"--workload-jwks-file=/run/spiffe/bundle.jwks"} {
			if !slices.Contains(args, want) {
				t.Errorf("the connector's arguments = %q, want %s", args, want)
			}
		}
		volume, mount := workloadVolume(t, connector)
		if volume.CSI == nil || volume.CSI.Driver != "csi.spiffe.io" || mount.MountPath != "/run/spiffe" {
			t.Errorf("the workload identity volume = %+v mounted at %s, want the CSI driver's at /run/spiffe",
				volume, mount.MountPath)
		}
	})
	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"no audience and no machine origin": {append(slices.Clone(brokerValues), brokerServices,
			`--set=connector.workloadIdentity.audience=`), "connector.workloadIdentity.audience is required"},
		"spiffe without a volume": {append(slices.Clone(brokerValues), brokerServices,
			`--set=connector.workloadIdentity.method=spiffe`), "spiffe.volume is required"},
		"a method that is neither": {append(slices.Clone(brokerValues), brokerServices,
			`--set=connector.workloadIdentity.method=oidc`), "must be kubernetes or spiffe"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, test.args...); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("helm template = %v, want refused: %s", err, test.want)
			}
		})
	}
	t.Run("the audience is garam's token endpoint under the machine origin where none is set", func(t *testing.T) {
		objects := render(t, append(slices.Clone(brokerValues), brokerServices,
			`--set=connector.workloadIdentity.audience=`,
			`--set=connector.garamMachine.origin=https://machine.garam.example`,
			`--set=connector.garamMachine.url=https://machine.garam.example`)...)
		connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
		volume, _ := workloadVolume(t, connector)
		got := volume.Projected.Sources[0].ServiceAccountToken.Audience
		if got != "https://machine.garam.example/oauth/token" {
			t.Errorf("the workload identity volume's audience = %q, want the machine origin's token endpoint", got)
		}
	})
	t.Run("no services", func(t *testing.T) {
		objects := render(t, brokerValues...)
		connector := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-connector")
		args := connector.Spec.Template.Spec.Containers[0].Args
		for _, arg := range args {
			if strings.HasPrefix(arg, "--token-broker-services") {
				t.Errorf("without services the connector is given %s", arg)
			}
		}
		// Every bot's token is exchanged under the workload proof, so garam on is enough to carry it.
		if !slices.Contains(args, "--workload-proof=kubernetes") {
			t.Errorf("the connector's arguments = %q, want --workload-proof=kubernetes", args)
		}
	})
}
