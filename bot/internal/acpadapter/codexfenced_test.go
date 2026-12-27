package acpadapter_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/api/agent/v1alpha1"
	"github.com/garamsh/garam/bot/internal/acpadapter"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

func TestAdapter_LeavesTheAgentsSandboxOffInAFencedPlaceAlone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fenced string
		want   bool
	}{
		{"fenced", "1", true},
		{"not fenced", "", false},
		{"another value", "0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(guest.FencedVariable, tc.fenced)
			profile := fakeProfile()
			profile.Fenced = func(string) ([]string, error) {
				return []string{"FAKE_SANDBOX_OFF=1"}, nil
			}
			r := newRig(t, profile)
			r.start("s", r.spec)

			var seen agentSeen
			require.NoError(t, json.Unmarshal([]byte(said(t, r.runWith("s",
				v1alpha1.TaskRequest{ID: "one", Input: []v1alpha1.Input{{Text: askEnv}}}))), &seen))

			_, off := envOf(seen.Env, "FAKE_SANDBOX_OFF")
			assert.Equal(t, tc.want, off)
		})
	}
}

// Codex runs with no sandbox of its own only by a permission profile,
// which its approval policy and reviewer are named beside: its mode with
// no sandbox never asks.
func TestCodexFenced_StartsTheCodexOfCodexACPWithAProfileThatStillAsks(t *testing.T) {
	root := t.TempDir()
	modules := filepath.Join(root, "lib", "node_modules")
	acp := filepath.Join(modules, "@agentclientprotocol", "codex-acp", "dist", "index.js")
	codex := filepath.Join(modules, "@openai", "codex", "bin", "codex.js")
	for _, path := range []string{acp, codex} {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0o755))
	}
	bin := filepath.Join(root, "bin")
	require.NoError(t, os.Mkdir(bin, 0o755))
	require.NoError(t, os.Symlink(acp, filepath.Join(bin, "codex-acp")))
	t.Setenv("PATH", bin)

	env, err := acpadapter.Profiles["codex"].Fenced(t.TempDir())
	require.NoError(t, err)

	assert.Contains(t, env, "INITIAL_AGENT_MODE=permission-profile:garam")
	starter, ok := envOf(env, "CODEX_PATH")
	require.True(t, ok)
	out, err := exec.CommandContext(t.Context(), starter, "app-server").Output()
	require.NoError(t, err)
	assert.Equal(t, []string{
		"-c", `permissions.garam={filesystem={":root"="write"},network={enabled=true}}`,
		"-c", `default_permissions="garam"`,
		"-c", `approval_policy="on-request"`,
		"-c", `approvals_reviewer="auto_review"`,
		"app-server",
	}, strings.Split(strings.TrimSpace(string(out)), "\n"))
}
