package hostworkspace

import (
	"bufio"
	"context"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

const signIn = "ghs_the-sign-in-of-this-test"

// onGitHub is a provider with the workspace "lead", whose GitHub is a folder that holds o/r with the
// branches main and topic, and seed a repository that pushes to it.
func onGitHub(t *testing.T) (p *Provider, home, remote, seed string) {
	t.Helper()
	requireSandbox(t)
	p = newTestProvider(t, testConfig(t))
	p.minFree = 1
	running(t, p, "lead", v1alpha1.Spec{})
	remotes := t.TempDir()
	p.gitHub = gitHubRemote{base: remotes + "/", binds: []string{"--bind", remotes, remotes}}
	remote = filepath.Join(remotes, "o", "r.git")
	seed = t.TempDir()
	require.NoError(t, os.MkdirAll(remote, 0o700))
	hostGit(t, remote, "init", "--quiet", "--bare", "-b", "main")
	hostGit(t, seed, "init", "--quiet", "-b", "main")
	commitFile(t, seed, "file", "one")
	hostGit(t, seed, "tag", "v1")
	hostGit(t, seed, "push", "--quiet", remote, "main", "main:topic", "v1", "main:refs/pull/1/head")

	return p, p.layout("lead", false).data, remote, seed
}

func commitFile(t *testing.T, repo, name, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(repo, name), []byte(content+"\n"), 0o600))
	hostGit(t, repo, "add", name)
	hostGit(t, repo, "commit", "--quiet", "-m", content)

	return hostGit(t, repo, "rev-parse", "HEAD")
}

func fetch(t *testing.T, p *Provider, folder string, branches ...string) (GitHubFetched, error) {
	t.Helper()

	if len(branches) == 0 {
		branches = []string{"main", "topic"}
	}

	return p.FetchGitHub(t.Context(), "lead", GitHubFetch{Folder: folder, Repository: "o/r", Branches: branches, Token: signIn})
}

func push(t *testing.T, p *Provider, branch, replaces string) (string, error) {
	t.Helper()

	return p.PushGitHub(t.Context(), "lead", GitHubPush{Folder: "code/r", Repository: "o/r", Branch: branch, Replaces: replaces, Token: signIn})
}

func TestFetchGitHub_ClonesWhereThereIsNoRepository(t *testing.T) {
	p, home, remote, _ := onGitHub(t)

	got, err := fetch(t, p, "code/r")

	require.NoError(t, err)
	head := hostGit(t, remote, "rev-parse", "main")
	assert.Equal(t, "main", got.DefaultBranch)
	assert.Equal(t, []GitHubBranch{{"main", head}, {"topic", head}}, got.Branches)
	clone := filepath.Join(home, "code", "r")
	assert.Equal(t, "main", hostGit(t, clone, "branch", "--show-current"))
	assert.Equal(t, head, hostGit(t, clone, "rev-parse", "origin/topic"))
	assert.Equal(t, "https://github.com/o/r.git", hostGit(t, clone, "remote", "get-url", "origin"))
	assert.FileExists(t, filepath.Join(clone, "file"))
	assert.Empty(t, hostGit(t, clone, "tag"), "no tag is fetched")
	assert.NotContains(t, hostGit(t, clone, "for-each-ref"), "pull", "nor a ref of a pull request")
	assert.Empty(t, placeFiles(t, p, signIn), "the sign-in is in no file of the place's")
}

// placeFiles are the files below the place's folders that hold word.
func placeFiles(t *testing.T, p *Provider, word string) (found []string) {
	t.Helper()
	for _, dir := range []string{p.cfg.StateDir, p.cfg.RunnersDir} {
		require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() {
				return err
			}
			body, err := os.ReadFile(path) //nolint:gosec // the test's own
			if strings.Contains(string(body), word) {
				found = append(found, path)
			}
			return err
		}))
	}

	return found
}

func TestFetchGitHub_MovesTheRemotesBranchesAloneAndRunsNothingOfTheRepositorys(t *testing.T) {
	p, home, remote, seed := onGitHub(t)
	_, err := fetch(t, p, "code/r")
	require.NoError(t, err)
	clone := filepath.Join(home, "code", "r")
	was := hostGit(t, clone, "rev-parse", "main")
	require.NoError(t, os.WriteFile(filepath.Join(clone, "file"), []byte("mine\n"), 0o600))
	hooks := filepath.Join(clone, ".git", "hooks")
	require.NoError(t, os.MkdirAll(hooks, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(hooks, "reference-transaction"), //nolint:gosec // a hook is run
		[]byte("#!/bin/sh\ntouch /data/ran\n"), 0o700))
	head := commitFile(t, seed, "file", "two")
	hostGit(t, seed, "push", "--quiet", remote, "main")

	_, err = fetch(t, p, "code/r", "main")

	require.NoError(t, err)
	assert.Equal(t, head, hostGit(t, clone, "rev-parse", "origin/main"))
	assert.Equal(t, was, hostGit(t, clone, "rev-parse", "main"))
	body, err := os.ReadFile(filepath.Join(clone, "file"))
	require.NoError(t, err)
	assert.Equal(t, "mine\n", string(body))
	assert.NoFileExists(t, filepath.Join(home, "ran"))
}

func TestFetchGitHub_Refuses(t *testing.T) {
	p, home, _, _ := onGitHub(t)
	require.NoError(t, os.MkdirAll(filepath.Join(home, "full"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, "full", "kept"), nil, 0o600))
	require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(home, "link")))
	for _, c := range []struct {
		name string
		req  GitHubFetch
		want error
	}{
		{"a folder of other files", GitHubFetch{Folder: "full", Repository: "o/r", Branches: []string{"main"}, Token: signIn}, ErrNoRepository},
		{"a link", GitHubFetch{Folder: "link/r", Repository: "o/r", Branches: []string{"main"}, Token: signIn}, ErrNoRepository},
		{"out of the home", GitHubFetch{Folder: "../r", Repository: "o/r", Branches: []string{"main"}, Token: signIn}, v1alpha1.ErrInvalid},
		{"no branch named", GitHubFetch{Folder: "r", Repository: "o/r", Token: signIn}, v1alpha1.ErrInvalid},
		{"an address as a name", GitHubFetch{Folder: "r", Repository: "o/r?x=1", Branches: []string{"main"}, Token: signIn}, v1alpha1.ErrInvalid},
		{"no sign-in", GitHubFetch{Folder: "r", Repository: "o/r", Branches: []string{"main"}}, v1alpha1.ErrInvalid},
		{"no such repository", GitHubFetch{Folder: "r", Repository: "o/none", Branches: []string{"main"}, Token: signIn}, ErrGitHubNotFound},
		{"no such branch", GitHubFetch{Folder: "r", Repository: "o/r", Branches: []string{"none"}, Token: signIn}, ErrNoBranch},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := p.FetchGitHub(t.Context(), "lead", c.req)

			require.ErrorIs(t, err, c.want)
			assert.NoDirExists(t, filepath.Join(home, "r"))
		})
	}
	t.Run("more than it may pass", func(t *testing.T) {
		p.maxBundle = 64
		defer func() { p.maxBundle = 0 }()

		_, err := fetch(t, p, "r")

		require.ErrorIs(t, err, ErrCloneTooBig)
		assert.NoDirExists(t, filepath.Join(home, "r"))
	})
}

func TestPushGitHub_MakesAndMovesABranchForwardAndReplacesOnlyTheCommitNamed(t *testing.T) {
	p, home, remote, seed := onGitHub(t)
	_, err := fetch(t, p, "code/r")
	require.NoError(t, err)
	clone := filepath.Join(home, "code", "r")
	hostGit(t, clone, "checkout", "--quiet", "-b", "work")
	first := commitFile(t, clone, "mine", "one")

	sendAt := func(commit string) error {
		_, err := p.PushGitHub(t.Context(), "lead", GitHubPush{Folder: "code/r", Repository: "o/r", Branch: "work", Commit: commit, Token: signIn})
		return err
	}
	require.ErrorIs(t, sendAt(strings.Repeat("0123456789", 4)), ErrGitHubPushRejected, "the branch is not at the commit named")
	require.ErrorIs(t, sendAt("HEAD"), v1alpha1.ErrInvalid)
	assert.NotContains(t, hostGit(t, remote, "for-each-ref"), "refs/heads/work")
	require.NoError(t, sendAt(first))

	got, err := push(t, p, "work", "")

	require.NoError(t, err)
	assert.Equal(t, first, got)
	assert.Equal(t, first, hostGit(t, remote, "rev-parse", "work"))

	hostGit(t, clone, "commit", "--quiet", "--amend", "-m", "again")
	second := hostGit(t, clone, "rev-parse", "work")
	_, err = push(t, p, "work", "")
	require.ErrorIs(t, err, ErrGitHubPushRejected)
	_, err = push(t, p, "work", strings.Repeat("0123456789", 4))
	require.ErrorIs(t, err, ErrGitHubPushRejected)
	assert.Equal(t, first, hostGit(t, remote, "rev-parse", "work"))

	_, err = push(t, p, "work", first)
	require.NoError(t, err)
	assert.Equal(t, second, hostGit(t, remote, "rev-parse", "work"))

	main := hostGit(t, remote, "rev-parse", "main")
	commitFile(t, seed, "file", "theirs")
	hostGit(t, clone, "checkout", "--quiet", "--orphan", "other")
	commitFile(t, clone, "mine", "other")
	hostGit(t, clone, "branch", "--quiet", "-f", "main", "other")
	_, err = push(t, p, "main", main)
	require.ErrorIs(t, err, ErrGitHubDefaultBranch)
	hostGit(t, clone, "checkout", "--quiet", "-B", "main", "origin/main")
	commitFile(t, clone, "mine", "forward")
	_, err = push(t, p, "main", "")
	require.ErrorIs(t, err, ErrGitHubDefaultBranch, "nor is it moved forward")
	assert.Equal(t, main, hostGit(t, remote, "rev-parse", "main"))
	_, err = push(t, p, "none", "")
	require.ErrorIs(t, err, ErrNoBranch)
	_, err = push(t, p, "work", "HEAD")
	require.ErrorIs(t, err, v1alpha1.ErrInvalid)
	assert.Empty(t, placeFiles(t, p, signIn))
}

func TestGitHubEgress_ReachesGitHubAlone(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "e.sock")
	place := newTestProvider(t, testConfig(t))
	egress, err := startEgress(socket, gitHubEgress(), place.log, place.network)
	require.NoError(t, err)
	defer egress.close()
	for _, address := range []string{"example.com:443", "api.github.com:443", "github.com:22"} {
		var d net.Dialer
		conn, err := d.DialContext(t.Context(), "unix", socket)
		require.NoError(t, err)
		require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
		_, err = conn.Write([]byte("CONNECT " + address + " HTTP/1.1\r\nHost: " + address + "\r\n\r\n"))
		require.NoError(t, err)
		resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
		require.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, address)
		_ = conn.Close()
	}
}

func TestGitHub_RefusesABotWithNoSandboxOfItsOwnAndLeavesNothingBehind(t *testing.T) {
	requireSandbox(t)
	cfg := testConfig(t)
	opening(&cfg)
	p := newTestProvider(t, cfg)
	running(t, p, "lead", unisolatedSpec(openBot))

	_, err := fetch(t, p, "code/r")
	require.ErrorIs(t, err, ErrNoSandbox)
	_, err = push(t, p, "work", "")
	require.ErrorIs(t, err, ErrNoSandbox)
	assert.NoDirExists(t, p.passDir("lead"))
}

func TestFetchGitHub_LeavesNothingOfWhatPassedBetweenItsSteps(t *testing.T) {
	p, _, _, _ := onGitHub(t)

	_, err := fetch(t, p, "code/r")

	require.NoError(t, err)
	left, err := os.ReadDir(p.passDir("lead"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestFetchGitHub_KeepsTheOtherBranchesWhereTheRepositoryPrunes(t *testing.T) {
	p, home, _, _ := onGitHub(t)
	_, err := fetch(t, p, "code/r")
	require.NoError(t, err)
	clone := filepath.Join(home, "code", "r")
	hostGit(t, clone, "config", "fetch.prune", "true")

	_, err = fetch(t, p, "code/r", "main")

	require.NoError(t, err)
	assert.NotEmpty(t, hostGit(t, clone, "rev-parse", "origin/topic"))
}

func TestFetchGitHub_RefusesABranchThatLiesUnderOneHeld(t *testing.T) {
	p, home, remote, seed := onGitHub(t)
	_, err := fetch(t, p, "code/r")
	require.NoError(t, err)
	clone := filepath.Join(home, "code", "r")
	was := hostGit(t, clone, "rev-parse", "origin/main")
	commitFile(t, seed, "file", "two")
	hostGit(t, seed, "push", "--quiet", remote, "main", ":topic")
	hostGit(t, seed, "push", "--quiet", remote, "main:topic/next")

	_, err = fetch(t, p, "code/r", "topic/next")

	require.ErrorIs(t, err, ErrGitHubBranchClash)
	assert.Equal(t, was, hostGit(t, clone, "rev-parse", "origin/main"), "the home is as it was")
}

// Nothing a repository's settings name is run where its folder is written, and no address they rewrite
// is one the sign-in goes to.
func TestGitHub_RunsNoCommandOfTheRepositorysSettings(t *testing.T) {
	p, home, remote, seed := onGitHub(t)
	_, err := fetch(t, p, "code/r")
	require.NoError(t, err)
	clone := filepath.Join(home, "code", "r")
	hostGit(t, clone, "checkout", "--quiet", "-b", "work")
	mine := commitFile(t, clone, "mine", "one")
	for _, setting := range [][]string{
		{"core.fsmonitor", "touch /data/ran-fsmonitor"},
		{"hook.a.command", "touch /data/ran-hook"},
		{"hook.a.event", "reference-transaction"},
		{"hook.b.command", "touch /data/ran-push"},
		{"hook.b.event", "pre-push"},
		{"url./data/elsewhere.insteadOf", "https://github.com/"},
	} {
		hostGit(t, clone, "config", "--add", setting[0], setting[1])
	}
	head := commitFile(t, seed, "file", "two")
	hostGit(t, seed, "push", "--quiet", remote, "main")

	_, err = fetch(t, p, "code/r", "main")
	require.NoError(t, err)
	_, err = push(t, p, "work", "")
	require.NoError(t, err)

	assert.Equal(t, head, hostGit(t, remote, "rev-parse", "main"))
	assert.Equal(t, mine, hostGit(t, remote, "rev-parse", "work"))
	ran, err := filepath.Glob(filepath.Join(home, "ran*"))
	require.NoError(t, err)
	assert.Empty(t, ran)
}

func TestFetchGitHub_TwoAtOnceAreOneAfterTheOther(t *testing.T) {
	p, home, _, _ := onGitHub(t)
	ended := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := p.FetchGitHub(t.Context(), "lead", GitHubFetch{Folder: "code/r", Repository: "o/r", Branches: []string{"main"}, Token: signIn})
			ended <- err
		}()
	}

	require.NoError(t, <-ended)
	require.NoError(t, <-ended)
	left, err := filepath.Glob(filepath.Join(home, cloneTemp+"*"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestFetchGitHub_WaitsForTheFolderNoLongerThanTheRequestOrTheBot(t *testing.T) {
	p, home, _, _ := onGitHub(t)
	_, release, err := p.copies.alone(t.Context(), "lead")
	require.NoError(t, err)
	req := GitHubFetch{Folder: "code/r", Repository: "o/r", Branches: []string{"main"}, Token: signIn}
	short, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	_, err = p.FetchGitHub(short, "lead", req)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	ended := make(chan error, 1)
	go func() {
		_, err := p.FetchGitHub(t.Context(), "lead", req)
		ended <- err
	}()
	removing := make(chan func(), 1)
	go func() { removing <- p.copies.remove("lead") }()
	select {
	case err := <-ended:
		require.ErrorIs(t, err, v1alpha1.ErrNotFound)
	case <-time.After(30 * time.Second):
		t.Fatal("the fetch waits on for the folder of a Bot that goes")
	}
	release()
	(<-removing)()
	assert.NoDirExists(t, filepath.Join(home, "code"))
}

func TestValidGitHub_TakesEveryNameGitHubGives(t *testing.T) {
	for _, name := range []string{"o/.github", "name_corp/r", "o/-r"} {
		require.NoError(t, validGitHub(name, "t"), name)
	}
	for _, name := range []string{"o/.", "o/..", "-o/r", "o/r/x", "o/r?x"} {
		require.Error(t, validGitHub(name, "t"), name)
	}
}
