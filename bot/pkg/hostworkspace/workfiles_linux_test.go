package hostworkspace

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// hostGit runs git on the host, as the test that stands for a Bot does.
func hostGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...) //nolint:gosec // the test's own
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %q: %s", args, out)

	return strings.TrimSpace(string(out))
}

// leadAndWorker are two workspaces, the first with a repository at repo
// whose branch main holds one file.
func leadAndWorker(t *testing.T) (p *Provider, repo, home string) {
	t.Helper()
	requireSandbox(t)
	p = newTestProvider(t, testConfig(t))
	p.minFree = 1
	p, repo = leadAndWorkerOf(t, p)

	return p, repo, p.layout("worker", false).data
}

// leadAndWorkerOf makes them in p.
func leadAndWorkerOf(t *testing.T, p *Provider) (_ *Provider, repo string) {
	t.Helper()
	running(t, p, "lead", v1alpha1.Spec{})
	running(t, p, "worker", v1alpha1.Spec{})
	repo = filepath.Join(p.layout("lead", false).data, "repo")
	require.NoError(t, os.MkdirAll(repo, 0o700))
	hostGit(t, repo, "init", "--quiet", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "file"), []byte("one\n"), 0o600))
	hostGit(t, repo, "add", "file")
	hostGit(t, repo, "commit", "--quiet", "-m", "one")

	return p, repo
}

func cloneMain(t *testing.T, p *Provider) (Cloned, error) {
	t.Helper()

	return p.CloneRepository(t.Context(), p, "lead", "worker", Clone{Folder: "repo", Branch: "main", Name: "copy"})
}

// leftIn are the names in the worker's home that a clone could have made.
func leftIn(t *testing.T, home string) []string {
	t.Helper()
	all, err := os.ReadDir(home)
	require.NoError(t, err)
	names := []string{}
	for _, e := range all {
		if e.Name() == "copy" || strings.HasPrefix(e.Name(), ".clone-") {
			names = append(names, e.Name())
		}
	}

	return names
}

func TestCloneRepository_MakesACloneOnTheWorkersBranch(t *testing.T) {
	p, repo, home := leadAndWorker(t)
	base := hostGit(t, repo, "rev-parse", "main")
	hostGit(t, repo, "branch", "other")
	hostGit(t, repo, "remote", "add", "origin", "https://user:secretword@example.com/a/b.git")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "uncommitted"), []byte("x"), 0o600))
	// The named branch is copied whatever is checked out.
	hostGit(t, repo, "checkout", "--quiet", "--detach")

	cloned, err := cloneMain(t, p)

	require.NoError(t, err)
	assert.Equal(t, base, cloned.Base)
	copied := filepath.Join(home, "copy")
	assert.Equal(t, "worker/worker", hostGit(t, copied, "symbolic-ref", "--short", "HEAD"))
	assert.Equal(t, base, hostGit(t, copied, "rev-parse", "HEAD"))
	assert.FileExists(t, filepath.Join(copied, "file"))
	assert.NoFileExists(t, filepath.Join(copied, "uncommitted"))
	assert.Equal(t, "refs/heads/main\nrefs/heads/worker/worker",
		hostGit(t, copied, "for-each-ref", "--format=%(refname)"))
	assert.Equal(t, "https://example.com/a/b.git", hostGit(t, copied, "remote", "get-url", "origin"))
	config, err := os.ReadFile(filepath.Join(copied, ".git", "config"))
	require.NoError(t, err)
	assert.NotContains(t, string(config), "secretword")
	assert.NoFileExists(t, filepath.Join(copied, ".git", "objects", "info", "alternates"))
}

func TestCloneRepository_NothingTheSourceNamesRunsForTheWorker(t *testing.T) {
	p, repo, home := leadAndWorker(t)
	mark := filepath.Join(home, "ran")
	program := "#!/bin/sh\necho ran >>" + v1alpha1.DataPath + "/ran\n"
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "hooks", "post-checkout"), []byte(program), 0o700)) //nolint:gosec // a hook
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "run"), []byte(program), 0o700))                    //nolint:gosec // a program
	for _, key := range []string{"core.fsmonitor", "core.sshCommand"} {
		hostGit(t, repo, "config", key, v1alpha1.DataPath+"/repo/.git/run")
	}

	_, err := cloneMain(t, p)

	require.NoError(t, err)
	assert.NoFileExists(t, mark)
	assert.NoFileExists(t, filepath.Join(home, "copy", ".git", "hooks", "post-checkout"))
	config, err := os.ReadFile(filepath.Join(home, "copy", ".git", "config"))
	require.NoError(t, err)
	assert.NotContains(t, string(config), "sshCommand")
	assert.NotContains(t, string(config), "fsmonitor")
}

// A step shows one home: a repository that borrows another Bot's objects
// finds none of them.
func TestCloneRepository_ARepositoryReachesNoOtherHome(t *testing.T) {
	p, repo, home := leadAndWorker(t)
	running(t, p, "third", v1alpha1.Spec{})
	theirs := filepath.Join(p.layout("third", false).data, "theirs")
	require.NoError(t, os.MkdirAll(theirs, 0o700))
	hostGit(t, theirs, "init", "--quiet", "-b", "main")
	require.NoError(t, os.WriteFile(filepath.Join(theirs, "secret"), []byte("theirs\n"), 0o600))
	hostGit(t, theirs, "add", "secret")
	hostGit(t, theirs, "commit", "--quiet", "-m", "theirs")
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".git", "objects", "info", "alternates"),
		[]byte(filepath.Join(theirs, ".git", "objects")+"\n"), 0o600))
	hostGit(t, repo, "update-ref", "refs/heads/stolen", hostGit(t, theirs, "rev-parse", "HEAD"))
	require.Equal(t, "theirs", hostGit(t, repo, "show", "stolen:secret"), "control: the host reads them")

	_, err := p.CloneRepository(t.Context(), p, "lead", "worker", Clone{Folder: "repo", Branch: "stolen", Name: "copy"})

	require.Error(t, err)
	assert.Empty(t, leftIn(t, home))
}

// A step has no network: a repository that fetches what it lacks from
// its remote reaches nobody.
func TestCloneRepository_ARepositoryReachesNoNetwork(t *testing.T) {
	p, repo, home := leadAndWorker(t)
	var listen net.ListenConfig
	listener, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	var reached atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			reached.Add(1)
			_ = conn.Close()
		}
	}()
	blob := hostGit(t, repo, "rev-parse", "main:file")
	for _, set := range [][]string{
		{"core.repositoryformatversion", "1"},
		{"extensions.partialClone", "origin"},
		{"remote.origin.promisor", "true"},
		{"remote.origin.url", "git://" + listener.Addr().String() + "/r"},
	} {
		hostGit(t, repo, "config", set[0], set[1])
	}
	require.NoError(t, os.Remove(filepath.Join(repo, ".git", "objects", blob[:2], blob[2:])))
	fetch := exec.Command("git", "-C", repo, "cat-file", "-s", blob) //nolint:gosec // the test's own
	require.Error(t, fetch.Run())
	require.Eventually(t, func() bool { return reached.Load() == 1 }, 5*time.Second, time.Millisecond,
		"control: on the host git reaches the remote")

	_, err = cloneMain(t, p)

	require.Error(t, err)
	assert.Equal(t, int32(1), reached.Load())
	assert.Empty(t, leftIn(t, home))
}

// A workspace is not removed while a repository is copied into it.
// blockedCopy begins a clone that stays in its first step: the source's
// settings name a pipe, which git waits on.
func blockedCopy(t *testing.T, p *Provider, repo string) chan error {
	t.Helper()
	require.NoError(t, unix.Mkfifo(filepath.Join(repo, ".git", "pipe"), 0o600))
	hostGit(t, repo, "config", "include.path", "pipe")
	done := make(chan error, 1)
	go func() { _, err := cloneMain(t, p); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("the copy did not wait: %v", err)
	case <-time.After(time.Second):
	}

	return done
}

func TestCloneRepository_ARemovalCancelsACopy(t *testing.T) {
	for _, removed := range []v1alpha1.Name{"worker", "lead"} {
		t.Run(string(removed), func(t *testing.T) {
			p, repo, home := leadAndWorker(t)
			done := blockedCopy(t, p, repo)
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			deleted := make(chan error, 1)
			go func() { deleted <- p.Delete(ctx, removed) }()
			select {
			case err := <-deleted:
				require.NoError(t, err)
			case <-ctx.Done():
				// Let go of the pipe, so the copy and the removal end.
				pipe, err := os.OpenFile(filepath.Join(repo, ".git", "pipe"), os.O_WRONLY|unix.O_NONBLOCK, 0)
				require.NoError(t, err)
				require.NoError(t, pipe.Close())
				t.Fatal("the removal waits for the copy")
			}

			select {
			case err := <-done:
				require.Error(t, err)
			case <-ctx.Done():
				t.Fatal("the copy goes on")
			}
			assert.NoDirExists(t, p.layout(removed, false).data)
			if removed == "lead" {
				assert.Empty(t, leftIn(t, home))
			}
		})
	}
}

func TestCloneRepository_RefusesASourceWithoutItsWholeHistory(t *testing.T) {
	p, repo, home := leadAndWorker(t)
	require.NoError(t, os.WriteFile(filepath.Join(repo, "file"), []byte("two\n"), 0o600))
	hostGit(t, repo, "commit", "--quiet", "-am", "two")
	data := p.layout("lead", false).data
	hostGit(t, repo, "config", "uploadpack.allowFilter", "true")
	hostGit(t, data, "clone", "--quiet", "--depth", "1", "file://"+repo, "shallow")
	hostGit(t, data, "clone", "--quiet", "--filter=blob:none", "--no-checkout", "file://"+repo, "partial")
	for _, folder := range []string{"shallow", "partial"} {
		t.Run(folder, func(t *testing.T) {
			_, err := p.CloneRepository(t.Context(), p, "lead", "worker", Clone{Folder: folder, Branch: "main", Name: "copy"})

			require.ErrorIs(t, err, ErrIncomplete)
			assert.Empty(t, leftIn(t, home))
		})
	}
}

func TestCloneRepository_Refusals(t *testing.T) {
	p, repo, home := leadAndWorker(t)
	data := p.layout("lead", false).data
	require.NoError(t, os.Symlink("repo", filepath.Join(data, "link")))
	require.NoError(t, os.MkdirAll(filepath.Join(data, "empty"), 0o700))
	hostGit(t, filepath.Join(data, "empty"), "init", "--quiet", "-b", "main")
	require.NoError(t, os.MkdirAll(filepath.Join(repo, "sub"), 0o700))
	for _, tc := range []struct {
		name  string
		clone Clone
		want  error
	}{
		{"no folder", Clone{Folder: "nowhere", Branch: "main", Name: "copy"}, ErrNoRepository},
		{"a folder inside a repository", Clone{Folder: "repo/sub", Branch: "main", Name: "copy"}, ErrNoRepository},
		{"a link", Clone{Folder: "link", Branch: "main", Name: "copy"}, ErrNoRepository},
		{"above the home", Clone{Folder: "../data/repo", Branch: "main", Name: "copy"}, ErrNoRepository},
		{"no branch", Clone{Folder: "repo", Branch: "gone", Name: "copy"}, ErrNoBranch},
		{"an option as a branch", Clone{Folder: "repo", Branch: "--all", Name: "copy"}, ErrNoBranch},
		{"no commit", Clone{Folder: "empty", Branch: "main", Name: "copy"}, ErrNoBranch},
		{"a path as a name", Clone{Folder: "repo", Branch: "main", Name: "../copy"}, v1alpha1.ErrInvalid},
		{"the adapter's repository", Clone{Folder: "repo", Branch: "main", Name: "repo"}, v1alpha1.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.CloneRepository(t.Context(), p, "lead", "worker", tc.clone)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, leftIn(t, home))
		})
	}
}

func TestCloneRepository_ChangesNothingThatIsThere(t *testing.T) {
	p, _, home := leadAndWorker(t)
	require.NoError(t, os.WriteFile(filepath.Join(home, "copy"), []byte("mine"), 0o600))

	_, err := cloneMain(t, p)

	require.ErrorIs(t, err, ErrCloneExists)
	kept, err := os.ReadFile(filepath.Join(home, "copy"))
	require.NoError(t, err)
	assert.Equal(t, "mine", string(kept))
	assert.Equal(t, []string{"copy"}, leftIn(t, home))
}

func TestCloneRepository_RefusesPastItsLimitsAndLeavesNothing(t *testing.T) {
	p, _, home := leadAndWorker(t)
	for _, tc := range []struct {
		name               string
		maxBundle, minFree int64
		want               error
	}{
		{"a bundle too large", 10, 1, ErrCloneTooBig},
		{"no room left", 0, 1 << 60, ErrNoRoom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p.maxBundle, p.minFree = tc.maxBundle, tc.minFree

			_, err := cloneMain(t, p)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, leftIn(t, home))
		})
	}
	p.maxBundle, p.minFree = 0, 1
	_, err := cloneMain(t, p)
	require.NoError(t, err, "control: within the limits it is made")
}

func TestSweepCopies_RemovesWhatAnEndedCopyLeft(t *testing.T) {
	p, _, home := leadAndWorker(t)
	left := filepath.Join(home, ".clone-"+strings.Repeat("a", 26))
	pass := filepath.Join(p.passDir("worker"), "clone-1")
	kept := filepath.Join(home, ".clone-mine")
	for _, dir := range []string{left, left + "-check", pass, kept} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
	}

	p.sweepCopies()

	assert.NoDirExists(t, left)
	assert.NoDirExists(t, left+"-check")
	assert.NoDirExists(t, pass)
	assert.DirExists(t, kept)
}

func TestCopies_WaitForARemovalByTheSourcesOwnProvider(t *testing.T) {
	p, _, _ := leadAndWorker(t)
	// A place has a provider with a network and one without.
	other := newTestProvider(t, p.cfg)
	removed := other.copies.remove("lead")
	done := make(chan error, 1)

	go func() {
		_, err := p.CloneRepository(t.Context(), other, "lead", "worker", Clone{Folder: "repo", Branch: "main", Name: "copy"})
		done <- err
	}()

	assert.Never(t, func() bool { return len(done) > 0 }, 300*time.Millisecond, 10*time.Millisecond)
	removed()
	require.ErrorIs(t, <-done, v1alpha1.ErrNotFound)
}
