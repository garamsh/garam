//go:build unix

package loginrun

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/daemon/v1alpha1"
	"github.com/garamsh/garam/bot/internal/daemon"
)

// standInClaude is a `claude` that prints an address, waits for the person to finish, and then writes
// its own login into CLAUDE_CONFIG_DIR as Claude Code does. It records the environment it was given.
func standInClaude(t *testing.T) (program, finish, seen string) {
	t.Helper()
	bin := t.TempDir()
	finish, seen = filepath.Join(t.TempDir(), "finish"), filepath.Join(t.TempDir(), "seen")
	script := `#!/bin/sh
if [ "$1 $2" = "auth status" ]; then [ -e "$CLAUDE_CONFIG_DIR/.credentials.json" ]; exit $?; fi
[ "$1 $2" = "auth login" ] || exit 2
printf 'CONFIG=%s\nOAUTH=%s\nKEY=%s\n' "$CLAUDE_CONFIG_DIR" "$CLAUDE_CODE_OAUTH_TOKEN" "$ANTHROPIC_API_KEY" > '` + seen + `'
printf 'Opening browser to sign in\nIf the browser did not open, visit: https://claude.ai/oauth/authorize?code=true&client_id=x\n'
while [ ! -e '` + finish + `' ]; do sleep 0.05; done
[ -s '` + finish + `' ] && exit 1
[ -e '` + finish + `.abandon' ] && exit 0
printf '{}' > "$CLAUDE_CONFIG_DIR/.credentials.json"
printf 'Login successful.\\n'
`
	program = filepath.Join(bin, "claude")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))

	return program, finish, seen
}

func TestClaude_SignsInInTheFolderWithClaudeCodesOwnLoginAndReadsNothingOfIt(t *testing.T) {
	program, finish, seen := standInClaude(t)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "from-the-daemons-environment")
	t.Setenv("CLAUDE_CODE_OTHER", "x")
	t.Setenv("ANTHROPIC_API_KEY", "key-of-the-daemon")
	folder := t.TempDir()

	run, err := NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), folder)
	require.NoError(t, err)
	assert.Equal(t, "https://claude.ai/oauth/authorize?code=true&client_id=x", run.URL())
	device, ok := run.(daemon.LoginDeviceSignIn)
	require.True(t, ok)
	assert.Empty(t, device.UserCode())

	env, err := os.ReadFile(seen)
	require.NoError(t, err)
	assert.Equal(t, "CONFIG="+folder+"\nOAUTH=\nKEY=\n", string(env), "the run takes the folder's login and none of the daemon's environment")

	require.NoError(t, os.WriteFile(finish, nil, 0o600))
	require.NoError(t, device.Wait(func() {}))
	assert.FileExists(t, filepath.Join(folder, ".credentials.json"), "Claude Code wrote its login itself")
}

func TestClaude_ASignInThatExitsWithAnErrorFailsAndACancelEndsTheRun(t *testing.T) {
	program, finish, _ := standInClaude(t)
	require.NoError(t, os.WriteFile(finish, []byte("fail"), 0o600))
	run, err := NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	assert.EqualError(t, err, "the sign-in of Claude Code did not complete")

	program, _, _ = standInClaude(t)
	run, err = NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	run.End()
	assert.Error(t, run.(daemon.LoginDeviceSignIn).Wait(func() {}))
}

func TestClaude_ARunThatPrintsNoAddressOrIsNeverFinishedEnds(t *testing.T) {
	silent := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(silent, []byte("#!/bin/sh\n[ \"$2\" = status ] && exit 1\nsleep 30\n"), 0o755))
	_, err := NewClaude(ClaudeConfig{Program: silent, ShowWithin: 200 * time.Millisecond}).SignInFolder(context.Background(), t.TempDir())
	assert.EqualError(t, err, "the sign-in of Claude Code showed no address in time")

	program, _, _ := standInClaude(t)
	run, err := NewClaude(ClaudeConfig{Program: program, AuthoriseWithin: 100 * time.Millisecond}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	assert.EqualError(t, err, "the sign-in was not finished in time")

	_, err = NewClaude(ClaudeConfig{Program: filepath.Join(t.TempDir(), "missing")}).SignInFolder(context.Background(), t.TempDir())
	assert.Error(t, err)
}

func TestClaude_ACleanExitWithNoSignInIsNotASignIn(t *testing.T) {
	program, finish, _ := standInClaude(t)
	require.NoError(t, os.WriteFile(finish+".abandon", nil, 0o600))
	require.NoError(t, os.WriteFile(finish, nil, 0o600))
	run, err := NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	assert.EqualError(t, err, "no sign-in in the account's folder is reported by Claude Code")
}

func TestClaude_AFolderAlreadySignedInNeedsTheRunToSayItSignedIn(t *testing.T) {
	for _, abandoned := range []bool{true, false} {
		program, finish, _ := standInClaude(t)
		if abandoned {
			require.NoError(t, os.WriteFile(finish+".abandon", nil, 0o600))
		}
		require.NoError(t, os.WriteFile(finish, nil, 0o600))
		folder := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(folder, ".credentials.json"), []byte("{}"), 0o600))
		run, err := NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), folder)
		require.NoError(t, err)
		err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
		if abandoned {
			assert.EqualError(t, err, "Claude Code did not report that the new sign-in finished")
		} else {
			assert.NoError(t, err)
		}
	}
}

func TestClaude_EndingARunEndsWhatItStarted(t *testing.T) {
	bin := t.TempDir()
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	script := "#!/bin/sh\n[ \"$2\" = status ] && exit 1\nsleep 60 &\necho $! > '" + pidFile + "'\nprintf 'https://claude.ai/oauth/authorize?x=1\\n'\nwait\n"
	program := filepath.Join(bin, "claude")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))
	run, err := NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	raw, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	require.NoError(t, syscall.Kill(pid, 0), "the child runs")
	run.End()
	assert.Eventually(t, func() bool { return syscall.Kill(pid, 0) != nil }, 5*time.Second, 20*time.Millisecond, "the child is gone with its group")
}

func TestClaude_StatusIsClaudeCodesOwnAnswerAboutTheFolder(t *testing.T) {
	program, _, _ := standInClaude(t)
	signer := NewClaude(ClaudeConfig{Program: program})
	folder := t.TempDir()

	assert.Equal(t, v1alpha1.LoginMissing, signer.Status(context.Background(), folder))
	require.NoError(t, os.WriteFile(filepath.Join(folder, ".credentials.json"), []byte("{}"), 0o600))
	assert.Equal(t, v1alpha1.LoginLoggedIn, signer.Status(context.Background(), folder))
	for _, absent := range []string{filepath.Join(t.TempDir(), "claude"), "no-such-claude-command"} {
		assert.Equal(t, v1alpha1.LoginNotInstalled, NewClaude(ClaudeConfig{Program: absent}).Status(context.Background(), folder), absent)
	}
}
