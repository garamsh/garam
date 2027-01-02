package hostworkspace

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// probingGit puts before git, in the folder commands of the provider, a program that
// fails any step that reaches the host's loopback, writes the home it
// copies from, or writes what the Bot's sandbox keeps in one it copies to.
func probingGit(t *testing.T) *Provider {
	t.Helper()
	requireSandbox(t)
	real, err := exec.LookPath("git")
	require.NoError(t, err)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	dir := shortDir(t)
	script := `#!/bin/bash
fail() { echo "probe: $1" >&2; exit 97; }
(exec 3<>/dev/tcp/127.0.0.1/` + port + `) 2>/dev/null && fail network
case " $* " in
*" bundle create "*) touch /workspace/probe 2>/dev/null && fail "the home copied from is writable" ;;
*) touch /workspace/repo/.git/hooks/probe 2>/dev/null && fail "the hooks are writable" ;;
esac
exec ` + real + ` "$@"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o700)) //nolint:gosec // a program
	p := newTestProvider(t, testConfig(t))
	p.folderPrograms = dir
	p.minFree = 1

	return p
}

func TestCloneRepository_EachStepReachesNoMoreThanItNeeds(t *testing.T) {
	p, repo := leadAndWorkerOf(t, probingGit(t))
	require.NoError(t, os.MkdirAll(filepath.Join(repo, ".git", "hooks"), 0o700))

	_, err := cloneMain(t, p)

	require.NoError(t, err)
	copied := filepath.Join(p.layout("worker", false).data, "copy")
	commitIn(t, copied, "new", "first")
	_, err = bring(t, p, workBranch)
	require.NoError(t, err)
	_, err = bring(t, p, Bring{Clone: "copy", Files: []string{"new"}, As: "w-1"})
	require.NoError(t, err)
}
