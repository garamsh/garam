//go:build chart

package chart

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
)

const managerCallerSecret = "garam-manager-mvmd-caller"

// machinesValues is a whole configuration of the manager's Machines.
var machinesValues = []string{
	"--set=manager.machines.enabled=true",
	"--set=manager.machines.url=https://orch.example:7600",
	"--set=manager.machines.root.configMap=orch-root",
	"--set=manager.machines.proxyAddress=proxy.example:443",
	"--set=manager.machines.rootDiskBytes=4294967296",
	"--set=manager.machines.cap=6",
	"--set=manager.machines.memoryBytes=12884901888",
	"--set=manager.machines.size.cpu=1",
	"--set=manager.machines.size.memoryBytes=2147483648",
	"--set=manager.machines.size.diskBytes=10737418240",
	"--set-json=manager.machines.orchEgress=[{\"cidr\":\"10.0.0.7/32\",\"port\":7600}]",
}

// machineArgs are the manager's --machine arguments in a render.
func machineArgs(t *testing.T, args ...string) []string {
	t.Helper()
	manager := named[appsv1.Deployment](t, render(t, args...), "Deployment", releaseNamespace, releaseName+"-manager")
	var found []string
	for _, arg := range manager.Spec.Template.Spec.Containers[0].Args {
		if strings.HasPrefix(arg, "--machine") {
			found = append(found, arg)
		}
	}
	return found
}

func TestChart_RunsEachBotAsAMachineOnlyWhereTheManagersMachinesAreOn(t *testing.T) {
	if got := machineArgs(t); len(got) != 0 {
		t.Errorf("with manager.machines off the manager is given %v", got)
	}
	if hasSecret(render(t), managerCallerSecret) {
		t.Errorf("with manager.machines off the manager's caller Secret is rendered")
	}

	on := render(t, machinesValues...)
	got := machineArgs(t, machinesValues...)
	for _, want := range []string{
		"--machines-url=https://orch.example:7600", "--machines-cap=6", "--machines-memory-bytes=12884901888",
		"--machine-cpu=1", "--machines-caller-secret=" + managerCallerSecret,
	} {
		if !slices.Contains(got, want) {
			t.Errorf("the manager's machine arguments = %v, want %s among them", got, want)
		}
	}
	if !hasSecret(on, managerCallerSecret) {
		t.Errorf("no caller Secret %s rendered", managerCallerSecret)
	}
	rules := roles(t, on)[releaseNamespace+"/"+releaseName+"-manager-machines"].Rules
	if len(rules) != 1 || !slices.Equal(rules[0].ResourceNames, []string{managerCallerSecret}) ||
		!slices.Equal(rules[0].Verbs, []string{"get", "update"}) {
		t.Errorf("the manager's Role for its caller Secret = %+v, want get and update of %s alone", rules, managerCallerSecret)
	}
}

func TestChart_RefusesTheManagersMachinesWithoutWhatTheyNeed(t *testing.T) {
	for name, unset := range map[string]string{
		"url":           "--set=manager.machines.url=",
		"root":          "--set=manager.machines.root.configMap=",
		"proxy address": "--set=manager.machines.proxyAddress=",
		"root disk":     "--set=manager.machines.rootDiskBytes=null",
		"cap":           "--set=manager.machines.cap=null",
		"memory":        "--set=manager.machines.memoryBytes=null",
		"size":          "--set=manager.machines.size.cpu=null",
		"orch egress":   "--set-json=manager.machines.orchEgress=[]",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, append(slices.Clone(machinesValues), unset)...); err == nil ||
				!strings.Contains(err.Error(), "manager.machines.") {
				t.Errorf("a render without the %s = %v, want refused naming it", name, err)
			}
		})
	}
}

// organizationValues are the default cluster's manager: Machines for the Bots of every namespace claimed
// for the release, with no watched namespace and no chart connector (garam ADR-0313).
var organizationValues = append(slices.Clone(machinesValues), "--set=manager.machines.organizationNamespaces=true",
	releaseNamespaceAlone, "--set=connector.enabled=false")

func TestChart_GivesTheDefaultClustersManagerTheBotsAndClaimsOfEveryNamespaceAndNothingElse(t *testing.T) {
	objects := render(t, organizationValues...)

	if found := forbidden(objects); !slices.Equal(found, []string{
		"ClusterRole " + releaseName + "-manager-organizations",
		"ClusterRoleBinding " + releaseName + "-manager-organizations",
	}) {
		t.Fatalf("the cluster rights rendered = %q, want the manager's organizations ClusterRole and its binding", found)
	}
	role := named[rbacv1.ClusterRole](t, objects, "ClusterRole", "", releaseName+"-manager-organizations")
	want := []rbacv1.PolicyRule{
		{APIGroups: []string{"bot.garam.sh"}, Resources: []string{"bots"}, Verbs: []string{"get", "list", "watch"}},
		{APIGroups: []string{"bot.garam.sh"}, Resources: []string{"bots/status"}, Verbs: []string{"update"}},
		{APIGroups: []string{"coordination.k8s.io"}, Resources: []string{"leases"}, ResourceNames: []string{claimName},
			Verbs: []string{"get", "list", "watch"}},
	}
	if !reflect.DeepEqual(role.Rules, want) {
		t.Errorf("the ClusterRole's rules = %+v, want %+v", role.Rules, want)
	}
	binding := named[rbacv1.ClusterRoleBinding](t, objects, "ClusterRoleBinding", "", releaseName+"-manager-organizations")
	if len(binding.Subjects) != 1 || binding.Subjects[0].Name != releaseName+"-manager" ||
		binding.Subjects[0].Namespace != releaseNamespace {
		t.Errorf("the ClusterRoleBinding's subjects = %+v, want the manager's ServiceAccount alone", binding.Subjects)
	}
	for _, object := range objects {
		if object.GetKind() == leaseKind || strings.HasSuffix(object.GetName(), "-watched") {
			t.Errorf("%s %s/%s is rendered: the default cluster's connector claims each namespace",
				object.GetKind(), object.GetNamespace(), object.GetName())
		}
	}
	manager := named[appsv1.Deployment](t, objects, "Deployment", releaseNamespace, releaseName+"-manager")
	for _, arg := range manager.Spec.Template.Spec.Containers[0].Args {
		if strings.HasPrefix(arg, "--watch-namespaces") {
			t.Errorf("the manager is given %s, want every namespace cached", arg)
		}
	}
}

func TestChart_RefusesTheOrganizationNamespacesBesideWhatTheyReplace(t *testing.T) {
	for name, args := range map[string][]string{
		"machines off": {"--set=manager.machines.organizationNamespaces=true", releaseNamespaceAlone, "--set=connector.enabled=false"},
		"watched":      append(slices.Clone(machinesValues), "--set=manager.machines.organizationNamespaces=true", "--set=connector.enabled=false"),
		"connector on": append(slices.Clone(machinesValues), "--set=manager.machines.organizationNamespaces=true", releaseNamespaceAlone),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, args...); err == nil ||
				!strings.Contains(err.Error(), "manager.machines.organizationNamespaces") {
				t.Errorf("a render with %s = %v, want refused naming manager.machines.organizationNamespaces", name, err)
			}
		})
	}
}

// machineService is the bot token server's Service the Bots' Machines reach (operator ADR 0110).
const machineService = "garam-connector-machines"

// machineConnectorValues give the Machines the connector's bot token server, at a name and from hosts
// of the documentation ranges.
var machineConnectorValues = append(slices.Clone(machinesValues),
	"--set=manager.machines.connector.url=https://bot-token.example.test:8443",
	"--set=manager.machines.connector.name=bot-token.example.test",
	"--set-json=manager.machines.connector.hostCIDRs=[\"192.0.2.0/24\"]",
)

func TestChart_GivesTheMachinesTheConnectorOnlyWhereItsURLIsSet(t *testing.T) {
	off := render(t, machinesValues...)
	for _, object := range off {
		if object.GetKind() == "Service" && object.GetName() == machineService {
			t.Errorf("Service %s is rendered with manager.machines.connector.url unset", machineService)
		}
	}
	for _, role := range roles(t, off) {
		for _, r := range rights(role.Rules) {
			if r.resource == "serviceaccounts/token" {
				t.Errorf("Role %s/%s grants %+v with manager.machines.connector.url unset", role.Namespace, role.Name, r)
			}
		}
	}

	on := render(t, machineConnectorValues...)
	if got := machineArgs(t, machineConnectorValues...); !slices.Contains(got, "--machines-connector-url=https://bot-token.example.test:8443") {
		t.Errorf("the manager's machine arguments = %v, want the connector's URL among them", got)
	}
	connector := named[appsv1.Deployment](t, on, "Deployment", releaseNamespace, releaseName+"-connector")
	if args := connector.Spec.Template.Spec.Containers[0].Args; !slices.Contains(args, "--bot-token-machine-name=bot-token.example.test") {
		t.Errorf("the connector's arguments = %v, want its certificate to name the Machines' name", args)
	}
	for _, namespace := range watched {
		manager := rights(roles(t, on)[namespace+"/"+releaseName+"-manager-watched"].Rules)
		for _, want := range []right{{"", "secrets", "get"}, {"", "secrets", "create"}, {"", "serviceaccounts/token", "create"}} {
			if !slices.Contains(manager, want) {
				t.Errorf("the manager's Role in %s lacks %+v", namespace, want)
			}
		}
		if connector := rights(roles(t, on)[namespace+"/"+releaseName+"-connector-watched"].Rules); !slices.Contains(connector, right{"", "secrets", "get"}) {
			t.Errorf("the connector's Role in %s cannot read a marker Secret", namespace)
		}
	}
}

func TestChart_OpensTheBotTokenPortToTheMachinesHostsAlone(t *testing.T) {
	objects := render(t, machineConnectorValues...)
	service := named[corev1.Service](t, objects, "Service", releaseNamespace, machineService)
	if service.Spec.Type != corev1.ServiceTypeLoadBalancer ||
		!slices.Equal(service.Spec.LoadBalancerSourceRanges, []string{"192.0.2.0/24"}) ||
		len(service.Spec.Ports) != 1 || service.Spec.Ports[0].Port != 8443 || service.Spec.Ports[0].TargetPort.StrVal != "bot-token" ||
		len(service.Spec.ExternalIPs) != 0 || service.Spec.LoadBalancerIP != "" {
		t.Errorf("Service %s = %+v, want a LoadBalancer of the bot token port admitting the hosts alone, at no fixed address",
			machineService, service.Spec)
	}
	var fromHosts bool
	for _, rule := range policy(t, objects, "connector").Spec.Ingress {
		for _, peer := range rule.From {
			if peer.IPBlock == nil {
				continue
			}
			if peer.IPBlock.CIDR != "192.0.2.0/24" || len(rule.Ports) != 1 || rule.Ports[0].Port.IntVal != 8443 {
				t.Errorf("the connector admits %+v on %+v, want the Machines' hosts on the bot token port alone", peer.IPBlock, rule.Ports)
			}
			fromHosts = true
		}
	}
	if !fromHosts {
		t.Errorf("the connector's NetworkPolicy admits no Machine's host")
	}
}

func TestChart_RefusesTheMachinesConnectorWithoutWhatItNeeds(t *testing.T) {
	for name, args := range map[string][]string{
		"connector off":   append(slices.Clone(machineConnectorValues), "--set=connector.enabled=false"),
		"no name":         append(slices.Clone(machineConnectorValues), "--set=manager.machines.connector.name="),
		"another name":    append(slices.Clone(machineConnectorValues), "--set=manager.machines.connector.name=other.example.test"),
		"a path":          append(slices.Clone(machineConnectorValues), "--set=manager.machines.connector.url=https://bot-token.example.test/v1"),
		"no hosts":        append(slices.Clone(machineConnectorValues), "--set-json=manager.machines.connector.hostCIDRs=[]"),
		"release watched": append(slices.Clone(machineConnectorValues), releaseNamespaceAlone),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := template(t, args...); err == nil || !strings.Contains(err.Error(), "manager.machines.connector") {
				t.Errorf("a render with %s = %v, want refused naming manager.machines.connector", name, err)
			}
		})
	}
}
