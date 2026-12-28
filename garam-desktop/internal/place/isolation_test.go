package place

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsolationOf(t *testing.T) {
	known := DaemonStatus{DeveloperModeKnown: true}
	dev := DaemonStatus{DeveloperModeKnown: true, DeveloperMode: true}
	others := DaemonStatus{DeveloperModeKnown: true, DeveloperMode: true, Unisolated: []string{"noah"}}
	tests := []struct {
		name     string
		kind     WorkspaceKind
		daemon   DaemonStatus
		isolated bool
		own      bool
		gaps     []Gap
	}{
		{"host sandbox", KindHostSandbox, known, false, true, []Gap{GapSharedKernel, GapShellReadsLogin}},
		{"host sandbox in developer mode", KindHostSandbox, dev, false, false, []Gap{GapSharedKernel, GapShellReadsLogin, GapDeveloperMode}},
		{"host sandbox beside a bot that runs without isolation", KindHostSandbox, others, false, true, []Gap{GapSharedKernel, GapShellReadsLogin}},
		{"host sandbox on a daemon that does not say", KindHostSandbox, DaemonStatus{}, false, false, []Gap{GapSharedKernel, GapShellReadsLogin, GapUnknown}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsolationOf(tt.kind, tt.daemon, "mira")
			assert.Equal(t, tt.kind, got.Kind)
			assert.Equal(t, tt.isolated, got.Isolated)
			assert.Equal(t, tt.own, got.OwnWorkspaceOnly)
			assert.Equal(t, tt.gaps, got.Gaps)
		})
	}
}
