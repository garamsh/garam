//go:build chart

package chart

import (
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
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
