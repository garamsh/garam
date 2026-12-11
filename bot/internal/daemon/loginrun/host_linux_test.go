package loginrun

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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

// hostToken is of the shape a long-lived token is.
var hostToken = "sk-ant-oat01-" + strings.Repeat("Hs7_-", 19)

// standInClaude writes a stand-in for the host's `claude` and answers its path. Its `setup-token`
// prints the address as 2.1.329 does and, on a terminal of 1000 columns given the code "the-code",
// the token. Its `-p` answers the provider's yes for the token where the run has a proxy and cannot
// read secret, and the provider's 401 otherwise, or always where refuse is set.
func standInClaude(t *testing.T, secret string, refuse bool) string {
	t.Helper()
	answer := `{"type":"result","is_error":false,"result":"OK"}`
	if refuse {
		answer = refused
	}
	script := `#!/bin/sh
case "$1" in
setup-token)
	printf '\033[2GBrowser\033[10Gdidn'"'"'t\033[17Gopen?\r\n'
	printf '\033]8;id=x;https://claude.com/cai/oauth/authorize?code=true\007https://claude.com/cai/oauth/authorize?code=true\033]8;;\007\r\n'
	printf '\033[2GPaste\033[8Gcode\033[13Ghere\r\n'
	read code
	[ "$code" = the-code ] || exit 1
	[ "$(stty size)" = "50 1000" ] || exit 1
	[ -n "$HTTPS_PROXY" ] || exit 1
	printf '\033[2GYour\033[7GOAuth\033[13Gtoken:\r\n\033[2G\033[38;5;220m%s\033[39m\r\n' '` + hostToken + `'
	;;
-p)
	if [ "$CLAUDE_CODE_OAUTH_TOKEN" = '` + hostToken + `' ] && [ -n "$HTTPS_PROXY" ] && ! cat '` + secret + `' 2>/dev/null; then
		echo '` + answer + `'
	else
		echo '` + refused + `'
	fi
	;;
*) exit 2 ;;
esac
`
	dir := filepath.Join(t.TempDir(), "bin")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, "claude")
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755)) //nolint:gosec // a program the test runs
	return path
}

// newHostRunner is a runner on the host whose harness is the stand-in, and the store it writes, not
// made yet.
func newHostRunner(t *testing.T, refuse bool) (daemon.LoginHarness, string) {
	t.Helper()
	requireHostSandbox(t)
	secret := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(secret, []byte("the owner's\n"), 0o600))
	helper, err := os.Executable()
	require.NoError(t, err)
	store := filepath.Join(t.TempDir(), "store")
	runner, err := NewHost(HostConfig{
		Harness: "claude-code", Store: store, Claude: standInClaude(t, secret, refuse),
		Sandbox: hostworkspace.SandboxConfig{RuntimeDir: t.TempDir(), Helper: helper, HelperArgs: []string{"sandbox-guest"}},
	})
	require.NoError(t, err)
	return runner, store
}

// TestHost_SignInWritesTheStoreAsTheDaemonsAccount runs the host runner's whole sign-in against a
// stand-in harness: on a terminal of 1000 columns, with the provider's hosts behind a proxy, it
// answers the address, takes the code and the token, and writes the token, mode 0600 and owned by the
// daemon's account, which the store's check and the verification then read (bot ADR 0062).
func TestHost_SignInWritesTheStoreAsTheDaemonsAccount(t *testing.T) {
	runner, store := newHostRunner(t, false)
	ctx := context.Background()

	before, err := runner.Check(ctx)
	require.NoError(t, err)
	require.Equal(t, daemon.TokenNone, before.Token, "the store starts empty")

	run, err := runner.SignIn(ctx)
	require.NoError(t, err)
	assert.Equal(t, "https://claude.com/cai/oauth/authorize?code=true", run.URL(), "LOGIN-5")
	digest, err := run.Code("the-code")
	require.NoError(t, err)
	assert.Equal(t, Digest(hostToken), digest)

	path := filepath.Join(store, tokenName)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "mode 0600 (LOGIN-4)")
	stat, ok := info.Sys().(*syscall.Stat_t)
	require.True(t, ok)
	assert.Equal(t, uint32(os.Getuid()), stat.Uid, "the daemon's account owns the token, as the host sandbox's workspaces run")
	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, hostToken, string(written), "the token alone")
	entries, err := os.ReadDir(store)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary file is left beside the token")

	after, err := runner.Check(ctx)
	require.NoError(t, err)
	assert.Equal(t, daemon.LoginFinding{Token: daemon.TokenPresent, Digest: Digest(hostToken)}, after)
	verified, err := runner.Verify(ctx)
	require.NoError(t, err)
	assert.Equal(t, daemon.VerdictVerified, verified.Verdict, "the verification reads the store and reaches the provider's hosts")
}

// TestHost_ARefusedTokenLeavesTheStore holds that a token the provider refuses never reaches the
// store; the sign-in above, whose provider takes it, is the control.
func TestHost_ARefusedTokenLeavesTheStore(t *testing.T) {
	runner, store := newHostRunner(t, true)
	run, err := runner.SignIn(context.Background())
	require.NoError(t, err)
	_, err = run.Code("the-code")
	require.ErrorContains(t, err, "refused")
	assert.NotContains(t, err.Error(), hostToken, "LOGIN-7")
	entries, err := os.ReadDir(store)
	require.NoError(t, err)
	assert.Empty(t, entries, "the store is as it was")
}

// TestHost_AnEndedSignInLeavesTheStore holds that a sign-in ended before its code ends its run and
// writes nothing (LOGIN-8).
func TestHost_AnEndedSignInLeavesTheStore(t *testing.T) {
	runner, store := newHostRunner(t, false)
	run, err := runner.SignIn(context.Background())
	require.NoError(t, err)
	assert.True(t, run.End())
	_, err = run.Code("the-code")
	require.Error(t, err)
	entries, err := os.ReadDir(store)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// TestHost_ACheckOfATokenTheDaemonCannotReadFails holds that a store whose token the daemon's
// account cannot read, as one a container run left owned by uid 65532, fails the check rather than
// reading as empty.
func TestHost_ACheckOfATokenTheDaemonCannotReadFails(t *testing.T) {
	runner, store := newHostRunner(t, false)
	path := filepath.Join(store, tokenName)
	require.NoError(t, os.WriteFile(path, []byte(hostToken), 0o600))
	ok, err := runner.Check(context.Background())
	require.NoError(t, err, "the control: a token the daemon reads")
	require.Equal(t, daemon.TokenPresent, ok.Token)

	require.NoError(t, os.Chmod(path, 0))
	_, err = runner.Check(context.Background())
	assert.ErrorContains(t, err, "the store's check exited 3", "the token could not be read")
}
