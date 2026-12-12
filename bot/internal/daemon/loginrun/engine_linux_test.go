package loginrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
)

// TestEngine_ASignInInTheHostSandboxSeesItsOwnHomeAndNotTheOwners signs a stand-in codex in through
// the host sandbox: the run writes its login at the HOME it is given, reaches nothing of the owner's
// files, and its login ends in the store.
func TestEngine_ASignInInTheHostSandboxSeesItsOwnHomeAndNotTheOwners(t *testing.T) {
	requireHostSandbox(t)
	secret := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(secret, []byte("the owner's\n"), 0o600))
	script := `#!/bin/sh
case "$1" in
login)
  [ "$HOME" = /home/login ] || exit 1
  if cat '` + secret + `' 2>/dev/null; then exit 1; fi
  printf 'Open https://auth.example/codex/device\nCode: WXYZ-12345\n'
  sleep 1
  mkdir -p "$HOME/.codex"
  printf '{"tokens":{"id_token":"` + jwtOf("owner") + `"}}' > "$HOME/.codex/auth.json"
  ;;
exec) grep -q 'id_token' "$HOME/.codex/auth.json" || exit 1 ;;
*) exit 2 ;;
esac
`
	dir := filepath.Join(t.TempDir(), "bin")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	program := filepath.Join(dir, "codex")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755)) //nolint:gosec // a program the test runs
	helper, err := os.Executable()
	require.NoError(t, err)
	runtime, err := os.MkdirTemp("", "e")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(runtime) })
	store := t.TempDir()
	h, err := NewEngine(EngineConfig{
		Harness: "codex", Store: store, Program: program,
		Sandbox: hostworkspace.SandboxConfig{RuntimeDir: runtime, Helper: helper, HelperArgs: []string{"sandbox-guest"}},
	})
	require.NoError(t, err)

	run, err := h.SignIn(context.Background())
	require.NoError(t, err)
	device := run.(daemon.LoginDeviceSignIn)
	assert.Equal(t, "https://auth.example/codex/device", device.URL())
	assert.Equal(t, "WXYZ-12345", device.UserCode())
	digest, err := device.Wait(func() {})
	require.NoError(t, err)
	assert.NotEmpty(t, digest)
	assert.FileExists(t, filepath.Join(store, "codex", "auth.json"))
	finding, err := h.Verify(context.Background())
	require.NoError(t, err)
	assert.Equal(t, daemon.VerdictVerified, finding.Verdict)
}

func TestNewEngine_RefusesAnEngineWhoseLoginTheDaemonDoesNotRun(t *testing.T) {
	for _, harness := range []string{"antigravity", "claude-code", ""} {
		_, err := NewEngine(EngineConfig{Harness: harness, Store: t.TempDir()})
		require.Error(t, err, harness)
	}
	_, err := NewEngine(EngineConfig{Harness: "codex", Store: "relative"})
	require.Error(t, err)
}
