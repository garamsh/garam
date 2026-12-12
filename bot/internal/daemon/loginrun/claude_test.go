package loginrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/garamsh/garam/bot/internal/daemon"
)

// standInClaude is a `claude` that prints an address, waits for the person to finish, and then writes
// its own login into CLAUDE_CONFIG_DIR as Claude Code does. It records the environment it was given.
func standInClaude(t *testing.T) (program, finish, seen string) {
	t.Helper()
	bin := t.TempDir()
	finish, seen = filepath.Join(t.TempDir(), "finish"), filepath.Join(t.TempDir(), "seen")
	script := `#!/bin/sh
[ "$1 $2" = "auth login" ] || exit 2
printf 'CONFIG=%s\nOAUTH=%s\nKEY=%s\n' "$CLAUDE_CONFIG_DIR" "$CLAUDE_CODE_OAUTH_TOKEN" "$ANTHROPIC_API_KEY" > '` + seen + `'
printf 'Opening browser to sign in\nIf the browser did not open, visit: https://claude.ai/oauth/authorize?code=true&client_id=x\n'
while [ ! -e '` + finish + `' ]; do sleep 0.05; done
[ -s '` + finish + `' ] && exit 1
printf '{}' > "$CLAUDE_CONFIG_DIR/.credentials.json"
`
	program = filepath.Join(bin, "claude")
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))

	return program, finish, seen
}

func TestClaude_SignsInInTheFolderWithClaudeCodesOwnLoginAndReadsNothingOfIt(t *testing.T) {
	program, finish, seen := standInClaude(t)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "from-the-daemons-environment")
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
	digest, err := device.Wait(func() {})
	require.NoError(t, err)
	assert.Empty(t, digest, "the daemon answers no digest: it reads no login")
	assert.FileExists(t, filepath.Join(folder, ".credentials.json"), "Claude Code wrote its login itself")
}

func TestClaude_ASignInThatExitsWithAnErrorFailsAndACancelEndsTheRun(t *testing.T) {
	program, finish, _ := standInClaude(t)
	require.NoError(t, os.WriteFile(finish, []byte("fail"), 0o600))
	run, err := NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	_, err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	assert.EqualError(t, err, "Claude Code's sign-in did not complete")

	program, _, _ = standInClaude(t)
	run, err = NewClaude(ClaudeConfig{Program: program}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	assert.True(t, run.End())
	_, err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	assert.Error(t, err)
}

func TestClaude_ARunThatPrintsNoAddressOrIsNeverFinishedEnds(t *testing.T) {
	silent := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(silent, []byte("#!/bin/sh\nsleep 30\n"), 0o755))
	_, err := NewClaude(ClaudeConfig{Program: silent, ShowWithin: 200 * time.Millisecond}).SignInFolder(context.Background(), t.TempDir())
	assert.EqualError(t, err, "Claude Code's sign-in showed no address in time")

	program, _, _ := standInClaude(t)
	run, err := NewClaude(ClaudeConfig{Program: program, AuthoriseWithin: 100 * time.Millisecond}).SignInFolder(context.Background(), t.TempDir())
	require.NoError(t, err)
	_, err = run.(daemon.LoginDeviceSignIn).Wait(func() {})
	assert.EqualError(t, err, "the sign-in was not finished in time")

	_, err = NewClaude(ClaudeConfig{Program: filepath.Join(t.TempDir(), "missing")}).SignInFolder(context.Background(), t.TempDir())
	assert.Error(t, err)
}
