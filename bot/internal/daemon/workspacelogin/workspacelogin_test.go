//go:build unix

package workspacelogin

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	workspace "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// hostExec runs a workspace's commands on the host, which stands in for the workspace: the scripts
// are the real ones, the `claude` is a stand-in.
type hostExec struct{ commands [][]string }

func (h *hostExec) Exec(ctx context.Context, _ workspace.Name, req workspace.ExecRequest) (workspace.ExecResult, error) {
	h.commands = append(h.commands, req.Command)
	cmd := exec.CommandContext(ctx, req.Command[0], req.Command[1:]...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code, err = ee.ExitCode(), nil
	}

	return workspace.ExecResult{ExitCode: int32(code), Stdout: []byte(out.String()), Stderr: []byte(errOut.String())}, err
}

// standInClaude prints an address, reads one line of code from its standard input, and then holds a
// login in its own folder, as Claude Code does.
func standInClaude(t *testing.T, home string) string {
	t.Helper()
	program := filepath.Join(t.TempDir(), "claude")
	script := `#!/bin/sh
if [ "$1 $2" = "auth status" ]; then [ -e '` + home + `/login' ]; exit $?; fi
printf '\033[1mOpen\033[0m https://claude.ai/oauth/authorize?code=true&x=1\n'
read -r code
[ "$code" = "good-code" ] && printf ok > '` + home + `/login'
`
	require.NoError(t, os.WriteFile(program, []byte(script), 0o755))

	return program
}

func TestSignIn_ShowsTheAddressTakesTheCodeThroughTheFIFOAndAsksClaudeCodeForTheResult(t *testing.T) {
	home := t.TempDir()
	cfg := Config{Program: standInClaude(t, home), Poll: 20 * time.Millisecond}
	ex := &hostExec{}
	s, err := Start(t.Context(), ex, "w", cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Cancel(context.Background()) })

	address, err := s.Address(t.Context(), 5*time.Second)
	require.NoError(t, err)
	assert.Equal(t, "https://claude.ai/oauth/authorize?code=true&x=1", address)
	signed, err := s.SignedIn(t.Context())
	require.NoError(t, err)
	assert.False(t, signed, "nothing is signed in before the code")

	require.NoError(t, s.SubmitCode(t.Context(), "good-code"))
	require.Eventually(t, func() bool { ok, _ := s.SignedIn(t.Context()); return ok }, 5*time.Second, 20*time.Millisecond)
	for _, c := range ex.commands {
		assert.NotContains(t, strings.Join(c, " "), home+"/login", "no command names the credential")
	}

	require.NoError(t, s.Cancel(t.Context()))
	assert.NoDirExists(t, s.dir)
}

func TestSignIn_RefusesACodeThatIsNotOneLineAndAnAddressThatNeverComes(t *testing.T) {
	silent := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(silent, []byte("#!/bin/sh\nsleep 30\n"), 0o755))
	cfg := Config{Program: silent, Poll: 20 * time.Millisecond}
	s, err := Start(t.Context(), &hostExec{}, "w", cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Cancel(context.Background()) })

	_, err = s.Address(t.Context(), 200*time.Millisecond)
	assert.ErrorIs(t, err, ErrNoAddress)
	for _, code := range []string{"", "two\nlines", "tab\there", strings.Repeat("x", MaxCode+1)} {
		assert.Error(t, s.SubmitCode(t.Context(), code), "%q", code)
	}
}

func TestSignIn_ACodeAfterTheLoginHasEndedFailsAtOnceAndCancelEndsTheGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	program := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nsleep 60 &\necho $! > '"+pidFile+"'\nprintf 'https://claude.ai/x\\n'\nwait\n"), 0o755))
	s, err := Start(t.Context(), &hostExec{}, "w", Config{Program: program, Poll: 20 * time.Millisecond})
	require.NoError(t, err)
	_, err = s.Address(t.Context(), 5*time.Second)
	require.NoError(t, err)
	raw, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	child := strings.TrimSpace(string(raw))
	require.NoError(t, exec.Command("kill", "-0", child).Run(), "the child runs")
	require.NoError(t, s.Cancel(t.Context()))
	assert.Eventually(t, func() bool { return exec.Command("kill", "-0", child).Run() != nil }, 5*time.Second, 20*time.Millisecond, "the child ended with the group")

	// The login is gone and its FIFO is still there: the code is refused at once, not after a timeout.
	dead := filepath.Join(t.TempDir(), "dead")
	require.NoError(t, os.Mkdir(dead, 0o700))
	require.NoError(t, exec.Command("mkfifo", filepath.Join(dead, "in")).Run())
	require.NoError(t, os.WriteFile(filepath.Join(dead, "pid"), []byte("999999\n"), 0o600))
	started := time.Now()
	gone := &SignIn{ex: &hostExec{}, name: "w", dir: dead}
	assert.EqualError(t, gone.SubmitCode(t.Context(), "code"), "the code could not be handed to Claude Code: its sign-in is not running")
	assert.Less(t, time.Since(started), 5*time.Second)
}

func TestSignIn_SignedInReadsClaudeCodesOwnAnswer(t *testing.T) {
	for out, want := range map[string]bool{`{"loggedIn": true}`: true, `{"loggedIn": false}`: false} {
		program := filepath.Join(t.TempDir(), "claude")
		require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\necho '"+out+"'\nexit 0\n"), 0o755))
		s := &SignIn{ex: &hostExec{}, name: "w", cfg: Config{Program: program}}
		got, err := s.SignedIn(t.Context())
		require.NoError(t, err)
		assert.Equal(t, want, got, out)
	}
}
