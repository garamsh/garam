package v1alpha1_test

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const digest = "registry.example/w@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func valid() v1alpha1.Spec {
	return v1alpha1.Spec{
		Image:      digest,
		Resources:  v1alpha1.Resources{CPU: 1, MemoryBytes: 1 << 30, DiskBytes: 1 << 30},
		Ports:      []uint16{7700},
		Egress:     []v1alpha1.EgressRule{{Prefix: netip.MustParsePrefix("10.0.0.0/8"), Protocol: v1alpha1.ProtocolTCP, Ports: []v1alpha1.PortRange{{First: 443, Last: 443}}}},
		Labels:     map[string]string{"bot.garam.sh/bot-uid": "6d3c0f1e-1b2a-4c5d-8e9f-0a1b2c3d4e5f", "attachment": "main", "empty": ""},
		SocketDirs: []v1alpha1.SocketDir{{Host: "/run/garam-bot-daemon/tools/w", Path: "/run/garam-tools"}},
		SecretBindings: []v1alpha1.SecretBinding{
			{Placeholder: "garam-stand-in-0123456789abcdef", Secret: "s-github"},
			{Placeholder: "garam-stand-in-fedcba9876543210", Secret: "s-linear"},
		},
	}
}

func TestParseName_NAME1(t *testing.T) {
	for _, ok := range []string{"a", "w-1", "0123456789012345678901234567890123456789012345678901234567890ab"} {
		_, err := v1alpha1.ParseName(ok)
		assert.NoError(t, err, ok)
	}
	for _, bad := range []string{"", "-a", "a-", "A", "a_b", "a.b", "0123456789012345678901234567890123456789012345678901234567890abc"} {
		_, err := v1alpha1.ParseName(bad)
		assert.ErrorIs(t, err, v1alpha1.ErrInvalid, bad)
	}
}

func TestSpecCheck_SPEC1(t *testing.T) {
	require.NoError(t, valid().Check()) // control
	for name, change := range map[string]func(*v1alpha1.Spec){
		"an image by tag":           func(s *v1alpha1.Spec) { s.Image = "registry.example/w:latest" },
		"no cpu":                    func(s *v1alpha1.Spec) { s.Resources.CPU = 0 },
		"no memory":                 func(s *v1alpha1.Spec) { s.Resources.MemoryBytes = 0 },
		"no disk":                   func(s *v1alpha1.Spec) { s.Resources.DiskBytes = 0 },
		"port 0":                    func(s *v1alpha1.Spec) { s.Ports = []uint16{0} },
		"a snapshot name not label": func(s *v1alpha1.Spec) { s.FromSnapshot = "Snap" },
		"a home name not a label":   func(s *v1alpha1.Spec) { s.HomeOf = "Home" },
		"a home and a snapshot":     func(s *v1alpha1.Spec) { s.HomeOf, s.FromSnapshot = "home", "snap" },
		"an egress rule without prefix": func(s *v1alpha1.Spec) {
			s.Egress = []v1alpha1.EgressRule{{Protocol: v1alpha1.ProtocolTCP}}
		},
		"an egress protocol of icmp": func(s *v1alpha1.Spec) { s.Egress[0].Protocol = "icmp" },
		"a prefix not canonical":     func(s *v1alpha1.Spec) { s.Egress[0].Prefix = netip.MustParsePrefix("10.0.0.1/8") },
		"a repeated port":            func(s *v1alpha1.Spec) { s.Ports = []uint16{7700, 7700} },
		"an empty env name":          func(s *v1alpha1.Spec) { s.Env = map[string]string{"": "v"} },
		"an env name holding =":      func(s *v1alpha1.Spec) { s.Env = map[string]string{"A=B": "v"} },
		"an egress range reversed":   func(s *v1alpha1.Spec) { s.Egress[0].Ports = []v1alpha1.PortRange{{First: 9, Last: 8}} },
		"an empty label key":         func(s *v1alpha1.Spec) { s.Labels = map[string]string{"": "v"} },
		"a label key of two slashes": func(s *v1alpha1.Spec) { s.Labels = map[string]string{"a/b/c": "v"} },
		"a label prefix not DNS":     func(s *v1alpha1.Spec) { s.Labels = map[string]string{"Bot.example/k": "v"} },
		"a label name of 64":         func(s *v1alpha1.Spec) { s.Labels = map[string]string{strings.Repeat("k", 64): "v"} },
		"a label value with a slash": func(s *v1alpha1.Spec) { s.Labels = map[string]string{"k": "a/b"} },
		"a label value of 64":        func(s *v1alpha1.Spec) { s.Labels = map[string]string{"k": strings.Repeat("v", 64)} },
		"a socket host relative":     func(s *v1alpha1.Spec) { s.SocketDirs[0].Host = "run/tools" },
		"a socket host not clean":    func(s *v1alpha1.Spec) { s.SocketDirs[0].Host = "/run/tools/" },
		"a socket host of /":         func(s *v1alpha1.Spec) { s.SocketDirs[0].Host = "/" },
		"a socket path relative":     func(s *v1alpha1.Spec) { s.SocketDirs[0].Path = "run/garam-tools" },
		"a socket path under /proc":  func(s *v1alpha1.Spec) { s.SocketDirs[0].Path = "/proc/tools" },
		"a socket path of the data":  func(s *v1alpha1.Spec) { s.SocketDirs[0].Path = v1alpha1.DataPath },
		"a socket path in the data":  func(s *v1alpha1.Spec) { s.SocketDirs[0].Path = v1alpha1.DataPath + "/tools" },
		"a socket path repeated": func(s *v1alpha1.Spec) {
			s.SocketDirs = append(s.SocketDirs, v1alpha1.SocketDir{Host: "/run/other", Path: s.SocketDirs[0].Path})
		},
		"a socket path under another": func(s *v1alpha1.Spec) {
			s.SocketDirs = append(s.SocketDirs, v1alpha1.SocketDir{Host: "/run/other", Path: s.SocketDirs[0].Path + "/inner"})
		},
		"an empty placeholder":          func(s *v1alpha1.Spec) { s.SecretBindings[0].Placeholder = "" },
		"a placeholder of 257":          func(s *v1alpha1.Spec) { s.SecretBindings[0].Placeholder = strings.Repeat("p", 257) },
		"a placeholder with a space":    func(s *v1alpha1.Spec) { s.SecretBindings[0].Placeholder = "stand in" },
		"a placeholder not ASCII":       func(s *v1alpha1.Spec) { s.SecretBindings[0].Placeholder = "stand-ïn" },
		"a placeholder repeated":        func(s *v1alpha1.Spec) { s.SecretBindings[1].Placeholder = s.SecretBindings[0].Placeholder },
		"a placeholder inside another":  func(s *v1alpha1.Spec) { s.SecretBindings[1].Placeholder = "0123456789" },
		"a placeholder holding another": func(s *v1alpha1.Spec) { s.SecretBindings[1].Placeholder = "x" + s.SecretBindings[0].Placeholder },
		"a secret name not a label":     func(s *v1alpha1.Spec) { s.SecretBindings[0].Secret = "S_github" },
		"no secret name":                func(s *v1alpha1.Spec) { s.SecretBindings[0].Secret = "" },
		"more bindings than MaxSecretBindings": func(s *v1alpha1.Spec) {
			s.SecretBindings = nil
			for i := range v1alpha1.MaxSecretBindings + 1 {
				s.SecretBindings = append(s.SecretBindings, v1alpha1.SecretBinding{Placeholder: fmt.Sprintf("stand-in-%03d", i), Secret: "s"})
			}
		},
	} {
		spec := valid()
		change(&spec)
		assert.ErrorIs(t, spec.Check(), v1alpha1.ErrInvalid, name)
		if name != "an image by tag" {
			spec.Image = ""
			assert.ErrorIs(t, spec.CheckHost(), v1alpha1.ErrInvalid, name+", on the host")
		}
	}
}

func TestSpecCheck_TakesAsManyBindingsAsTheBound_GATE2(t *testing.T) {
	spec := valid()
	spec.SecretBindings = nil
	for i := range v1alpha1.MaxSecretBindings {
		spec.SecretBindings = append(spec.SecretBindings, v1alpha1.SecretBinding{Placeholder: fmt.Sprintf("stand-in-%03d", i), Secret: "s"})
	}
	spec.SecretBindings[0].Placeholder = strings.Repeat("p", v1alpha1.MaxPlaceholder)
	require.NoError(t, spec.Check())
}

func TestSpecCheck_AnImageIsRequiredUnlessTheHostsToolsRun_HOST1(t *testing.T) {
	spec := valid()
	spec.Image = ""
	assert.ErrorIs(t, spec.Check(), v1alpha1.ErrInvalid, "no image, where the image runs")
	require.NoError(t, spec.CheckHost(), "no image, where the host's tools run")
	spec.Image = digest
	assert.ErrorIs(t, spec.CheckHost(), v1alpha1.ErrUnsupported, "an image, where the host's tools run")
}

func TestSameSpec_LIFE1(t *testing.T) {
	assert.True(t, v1alpha1.SameSpec(valid(), valid()))
	for name, change := range map[string]func(*v1alpha1.Spec){
		"another image":      func(s *v1alpha1.Spec) { s.Image = digest[:len(digest)-1] + "0" },
		"another env":        func(s *v1alpha1.Spec) { s.Env = map[string]string{"A": "b"} },
		"another port":       func(s *v1alpha1.Spec) { s.Ports = []uint16{7701} },
		"another rule port":  func(s *v1alpha1.Spec) { s.Egress[0].Ports = nil },
		"from a snapshot":    func(s *v1alpha1.Spec) { s.FromSnapshot = "s" },
		"more memory":        func(s *v1alpha1.Spec) { s.Resources.MemoryBytes++ },
		"another label":      func(s *v1alpha1.Spec) { s.Labels = map[string]string{"attachment": "other"} },
		"another socket dir": func(s *v1alpha1.Spec) { s.SocketDirs[0].Host = "/run/other" },
		"no socket dir":      func(s *v1alpha1.Spec) { s.SocketDirs = nil },
		"another secret":     func(s *v1alpha1.Spec) { s.SecretBindings[0].Secret = "s-other" },
		"bindings reordered": func(s *v1alpha1.Spec) {
			s.SecretBindings[0], s.SecretBindings[1] = s.SecretBindings[1], s.SecretBindings[0]
		},
		"a shared home": func(s *v1alpha1.Spec) { s.HomeOf = "home" },
		"no binding":    func(s *v1alpha1.Spec) { s.SecretBindings = nil },
	} {
		spec := valid()
		change(&spec)
		assert.False(t, v1alpha1.SameSpec(valid(), spec), name)
	}
}

// A larger disk on the same snapshot is a growth, which an implementation with GrowDisk makes in place;
// a smaller disk and another snapshot are not, and each refusal names which it is (LIFE-8).
func TestGrowsData_LIFE8(t *testing.T) {
	held := valid()
	larger, smaller, restored := valid(), valid(), valid()
	larger.Resources.DiskBytes *= 2
	smaller.Resources.DiskBytes /= 2
	restored.FromSnapshot = "snap"
	restored.Resources.DiskBytes *= 2

	assert.True(t, v1alpha1.GrowsData(held, larger))
	assert.False(t, v1alpha1.GrowsData(held, smaller), "a smaller disk is no growth")
	assert.False(t, v1alpha1.GrowsData(held, held), "the same disk is no growth")
	assert.False(t, v1alpha1.GrowsData(held, restored), "a larger disk from another snapshot is another data volume")

	assert.Contains(t, v1alpha1.DataDifference(held, larger), "does not grow in place")
	assert.Contains(t, v1alpha1.DataDifference(held, smaller), "never shrinks")
	assert.Contains(t, v1alpha1.DataDifference(held, restored), "snapshot")
	assert.Empty(t, v1alpha1.DataDifference(held, held))
}

func TestCheckPath_FILE1(t *testing.T) {
	for _, ok := range []string{"/workspace/a", "/run/garam-bot/agent/token", "/procfs"} {
		assert.NoError(t, v1alpha1.CheckPath(ok), ok)
	}
	for _, bad := range []string{"", "a", "/a/../b", "/a/", "/", "/proc", "/proc/1", "/sys/x", "/dev/null"} {
		assert.ErrorIs(t, v1alpha1.CheckPath(bad), v1alpha1.ErrInvalid, bad)
	}
}

// Whose data volume a workspace has is of its data volume, so another is no workload change (SHARE-1).
func TestSameData_TakesAnotherHomeAsAnotherVolume_SHARE1(t *testing.T) {
	shared := valid()
	shared.HomeOf = "home"
	assert.True(t, v1alpha1.SameData(shared, shared))
	assert.False(t, v1alpha1.SameData(valid(), shared))
	assert.Contains(t, v1alpha1.DataDifference(valid(), shared), "home")
	grown := shared
	grown.Resources.DiskBytes++
	assert.True(t, v1alpha1.GrowsData(shared, grown))
	assert.False(t, v1alpha1.GrowsData(valid(), grown))
}
