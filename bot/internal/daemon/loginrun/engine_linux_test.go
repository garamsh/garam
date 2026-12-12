package loginrun

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
	"github.com/garamsh/garam/bot/pkg/hostworkspace"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// TestMain lets the test binary be the host sandbox's guest helper, as garam-bot is in a place.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "sandbox-guest" {
		os.Exit(guest.Main(os.Args[2:], os.Stderr))
	}
	os.Exit(m.Run())
}

// requireHostSandbox skips a test on a host that refuses bubblewrap its namespaces, unless
// GARAM_BOT_REQUIRE_USERNS says the host must admit them, as CI does.
func requireHostSandbox(t *testing.T) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("the host sandbox does not run as root")
	}
	skip := func(reason string) {
		if os.Getenv("GARAM_BOT_REQUIRE_USERNS") != "" {
			t.Fatalf("GARAM_BOT_REQUIRE_USERNS is set but %s", reason)
		}
		t.Skip(reason)
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		skip("bubblewrap is not installed")
		return
	}
	if out, err := exec.Command(bwrap, "--unshare-user", "--unshare-net", "--ro-bind", "/", "/", "true").CombinedOutput(); err != nil {
		skip(fmt.Sprintf("this host refuses bubblewrap its namespaces: %v: %s", err, strings.TrimSpace(string(out))))
	}
}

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
