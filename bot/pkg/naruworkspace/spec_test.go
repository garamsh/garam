package naruworkspace

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/mvmd/lib/machineapi"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// TestPhase_FollowsTheMappingTable holds README §Mapping onto naru's Machine API's phase table, row by
// row; machineapifake reaches no phase but pending, running, stopping, stopped and deleting.
func TestPhase_FollowsTheMappingTable(t *testing.T) {
	for machine, want := range map[machineapi.Phase]v1alpha1.Phase{
		machineapi.PhasePending:  v1alpha1.PhasePending,
		machineapi.PhaseStarting: v1alpha1.PhasePending,
		machineapi.PhaseMoving:   v1alpha1.PhasePending,
		machineapi.PhaseRunning:  v1alpha1.PhaseRunning,
		machineapi.PhaseStopping: v1alpha1.PhaseStopping,
		machineapi.PhaseDeleting: v1alpha1.PhaseStopping,
		machineapi.PhaseStopped:  v1alpha1.PhaseStopped,
		machineapi.PhaseFailed:   v1alpha1.PhaseFailed,
		machineapi.PhaseLost:     v1alpha1.PhaseFailed,
		machineapi.PhaseUnknown:  v1alpha1.PhaseUnknown,
		"a later phase":          v1alpha1.PhaseUnknown,
	} {
		assert.Equal(t, want, phase(machine), "Machine phase %s", machine)
	}
}

func TestServiceHost_NamesTheDefaultServiceByTheMachineAlone(t *testing.T) {
	const id = "0123456789abcdef"
	address := machineapi.Address{Name: "m-" + id + ".example.test"}
	for port, want := range map[uint16]string{
		8080: "m-" + id + ".example.test",
		7:    "m-p7--" + id + ".example.test",
	} {
		host, err := serviceHost(id, address, []uint16{8080, 7}, port)
		require.NoError(t, err)
		assert.Equal(t, want, host, "port %d", port)
	}
}

func TestMachineSpec_MapsEveryField(t *testing.T) {
	spec := v1alpha1.Spec{
		Image:        "registry.example.test/w@sha256:0000000000000000000000000000000000000000000000000000000000000000",
		Resources:    v1alpha1.Resources{CPU: 2, MemoryBytes: 1 << 30, DiskBytes: 4 << 30},
		Env:          map[string]string{"A": "secret value"},
		Ports:        []uint16{8080, 7},
		Egress:       []v1alpha1.EgressRule{{Prefix: mustPrefix("192.0.2.0/24"), Protocol: v1alpha1.ProtocolTCP, Ports: []v1alpha1.PortRange{{First: 443, Last: 443}}}},
		FromSnapshot: "snap",
	}
	m := machineSpec(spec, 2<<30)
	assert.Equal(t, machineapi.Spec{
		Image: spec.Image, CPU: 2, MemoryBytes: 1 << 30, RootDiskBytes: 2 << 30,
		Volumes: []machineapi.Volume{{Name: "workspace", SizeBytes: 4 << 30, MountPath: "/workspace"}},
		Env:     map[string]string{"A": "secret value"},
		Services: []machineapi.Service{
			{Name: "p8080", Port: 8080, Protocol: machineapi.ServiceTCP},
			{Name: "p7", Port: 7, Protocol: machineapi.ServiceTCP},
		},
		NetworkPolicy: machineapi.NetworkPolicy{Egress: []machineapi.Rule{{Prefix: "192.0.2.0/24", Protocol: "tcp", Ports: []machineapi.PortRange{{First: 443, Last: 443}}}}},
		State:         machineapi.StateRunning,
		FromSnapshot:  &machineapi.SnapshotSource{Snapshot: "snap"},
	}, m)
	assert.NoError(t, m.Check(), "naru takes it")

	back := workspaceSpec(m.Redact())
	want := spec
	want.Env = map[string]string{"A": v1alpha1.Redacted}
	assert.True(t, v1alpha1.SameSpec(want, back), "a read maps back to the spec, its env redacted: %+v", back)
}

// TestMachineSpec_ACallerGatewayHostsReachTheMachineWithNoSecretBound holds GATE-1 at naru's Machine
// spec: the destinations are written as the Machine's gateway hosts, a read maps them back, and the
// provider binds no secret to any of them (bot ADR 0077).
func TestMachineSpec_ACallerGatewayHostsReachTheMachineWithNoSecretBound(t *testing.T) {
	hosts := []string{"api.anthropic.com:443", "claude.ai:443", "console.anthropic.com:443", "platform.claude.com:443"}
	spec := v1alpha1.Spec{Image: "example.test/img@sha256:" + strings.Repeat("a", 64), Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30}, GatewayHosts: hosts}
	m := machineSpec(spec, 1<<30)
	assert.Equal(t, hosts, m.GatewayHosts)
	assert.Empty(t, m.SecretBindings, "no secret is bound to a subscription host: the gateway tunnels it")
	assert.Equal(t, hosts, workspaceSpec(m).GatewayHosts)

	m = machineSpec(v1alpha1.Spec{Image: spec.Image, Resources: spec.Resources}, 1<<30)
	assert.Empty(t, m.GatewayHosts, "control: a spec with none writes none")
}

// TestMachineSpec_BindsEachStandInToTheCallersSecret holds GATE-2 at naru's Machine spec: each
// binding is written as the Machine's, in order, and a read maps it back.
func TestMachineSpec_BindsEachStandInToTheCallersSecret(t *testing.T) {
	bindings := []v1alpha1.SecretBinding{{Placeholder: "garam-stand-in-a", Secret: "s-github"}, {Placeholder: "garam-stand-in-b", Secret: "s-linear"}}
	spec := v1alpha1.Spec{
		Image: "example.test/img@sha256:" + strings.Repeat("a", 64), Resources: v1alpha1.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30},
		GatewayHosts: []string{"api.github.com:443"}, SecretBindings: bindings,
	}
	m := machineSpec(spec, 1<<30)
	assert.Equal(t, []machineapi.SecretBinding{{Placeholder: "garam-stand-in-a", Secret: "s-github"}, {Placeholder: "garam-stand-in-b", Secret: "s-linear"}}, m.SecretBindings)
	assert.NoError(t, m.Check(), "naru takes it")
	assert.Equal(t, bindings, workspaceSpec(m).SecretBindings)
}
