package hostworkspace

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
	"github.com/garamsh/garam/bot/internal/pcaddress"
	"github.com/garamsh/garam/bot/pkg/hostworkspace/guest"
)

// gitHubHost is the one host the step that holds a sign-in reaches.
const gitHubHost = "github.com"

// workMount is where the pushing step keeps what it makes.
const workMount = "/tmp/work"

// FetchGitHub writes branches of a repository of GitHub's into the home of the workspace name, cloning
// it where the folder holds none (garam ADR-0506 decision 1). The step that holds the sign-in shows no
// home, and the step that shows the home has no network. Where it fails or is refused, the home is as
// it was.
func (p *Provider) FetchGitHub(ctx context.Context, name v1alpha1.Name, f GitHubFetch) (GitHubFetched, error) {
	if err := validGitHub(f.Repository, f.Token); err != nil {
		return GitHubFetched{}, err
	}
	if len(f.Branches) == 0 || len(f.Branches) > maxBranches {
		return GitHubFetched{}, fmt.Errorf("%w: 1 to %d branches", v1alpha1.ErrInvalid, maxBranches)
	}
	ctx, pass, done, err := p.reachHome(ctx, name, f.Folder)
	if err != nil {
		return GitHubFetched{}, err
	}
	defer done()
	maxBytes, free := cmp.Or(p.maxBundle, maxBundle), cmp.Or(p.minFree, minFree)
	bundle := filepath.Join(passMount, bundleName)

	var got guest.GitHubDownloadAnswer
	err = p.networkCommand(ctx, "github-download", []string{"--bind", pass, passMount}, guest.GitHubDownloadRequest{
		URL: p.gitHubURL(f.Repository), Token: f.Token, Branches: f.Branches, Out: bundle,
		Work: filepath.Join(passMount, "work"), MaxBytes: maxBytes, MinFree: free,
	}, &got)
	if err := cmp.Or(err, refused(got.Refused)); err != nil {
		return GitHubFetched{}, err
	}

	home := p.layout(name, false).data
	binds, err := writtenHome(home)
	if err != nil {
		return GitHubFetched{}, err
	}
	binds = append(binds, "--ro-bind", pass, passMount)
	req := guest.GitHubApplyRequest{
		Home: v1alpha1.DataPath, Folder: f.Folder, Bundle: bundle, Origin: "https://" + gitHubHost + "/" + f.Repository + ".git",
		Temp: cloneTemp + strings.ToLower(rand.Text()), DefaultBranch: got.DefaultBranch, Bytes: got.Bytes,
		MaxBytes: maxBytes, MinFree: free,
	}
	var applied guest.GitHubApplyAnswer
	if err := p.folderCommand(ctx, "github-apply", binds, req, &applied); err != nil {
		// A command that was ended removed nothing of its own.
		req.Drop = true
		drop, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyTimeout)
		defer cancel()

		return GitHubFetched{}, errors.Join(err, p.folderCommand(drop, "github-apply", binds, req, &applied))
	}
	if err := refused(applied.Refused); err != nil {
		return GitHubFetched{}, err
	}
	out := GitHubFetched{DefaultBranch: got.DefaultBranch}
	for _, b := range got.Branches {
		out.Branches = append(out.Branches, GitHubBranch(b))
	}

	return out, nil
}

// PushGitHub pushes a branch of a repository in the home of the workspace name to GitHub and answers
// its commit (garam ADR-0506 decision 1). The step that shows the home, read-only, has no network, and
// the step that holds the sign-in shows no home.
func (p *Provider) PushGitHub(ctx context.Context, name v1alpha1.Name, push GitHubPush) (string, error) {
	if err := validGitHub(push.Repository, push.Token); err != nil {
		return "", err
	}
	if push.Replaces != "" && !commitID.MatchString(push.Replaces) ||
		push.Commit != "" && !commitID.MatchString(push.Commit) {
		return "", fmt.Errorf("%w: a commit is named by its 40 digits", v1alpha1.ErrInvalid)
	}
	ctx, pass, done, err := p.reachHome(ctx, name, push.Folder)
	if err != nil {
		return "", err
	}
	defer done()
	maxBytes, free := cmp.Or(p.maxBundle, maxBundle), cmp.Or(p.minFree, minFree)
	bundle := filepath.Join(passMount, bundleName)
	out, work := filepath.Join(pass, "out"), filepath.Join(pass, "work")
	if err := errors.Join(os.Mkdir(out, 0o700), os.Mkdir(work, 0o700)); err != nil {
		return "", err
	}

	var bundled guest.BundleAnswer
	err = p.folderCommand(ctx, "bundle",
		[]string{"--ro-bind", p.layout(name, false).data, v1alpha1.DataPath, "--bind", out, passMount},
		guest.BundleRequest{
			Home: v1alpha1.DataPath, Folder: push.Folder, Branch: push.Branch, Out: bundle, MaxBytes: maxBytes, MinFree: free,
		}, &bundled)
	err = cmp.Or(err, refused(bundled.Refused))
	if err := checked(bundled.Base, bundled.Bytes, err); err != nil {
		return "", err
	}
	if push.Commit != "" && bundled.Base != push.Commit {
		return "", ErrGitHubPushRejected
	}

	var sent guest.GitHubUploadAnswer
	err = p.networkCommand(ctx, "github-upload", []string{"--ro-bind", out, passMount, "--bind", work, workMount},
		guest.GitHubUploadRequest{
			URL: p.gitHubURL(push.Repository), Token: push.Token, Bundle: bundle, Branch: push.Branch,
			Commit: bundled.Base, Replaces: push.Replaces, Work: filepath.Join(workMount, "repo"), MaxBytes: maxBytes, MinFree: free,
		}, &sent)
	if err := cmp.Or(err, refused(sent.Refused)); err != nil {
		return "", err
	}

	return bundled.Base, nil
}

// reachHome holds the home of name against removal for a fetch or a push of folder, and gives it a
// folder for what passes between the steps. done ends both.
func (p *Provider) reachHome(ctx context.Context, name v1alpha1.Name, folder string) (context.Context, string, func(), error) {
	if _, err := v1alpha1.ParseName(string(name)); err != nil {
		return nil, "", nil, err
	}
	if !filepath.IsLocal(folder) || filepath.Clean(folder) == "." {
		return nil, "", nil, fmt.Errorf("%w: no folder below the home", v1alpha1.ErrInvalid)
	}
	rec, err := p.cfg.load(name)
	if err != nil {
		return nil, "", nil, err
	}
	if p.unsandboxed(rec.Spec) {
		return nil, "", nil, ErrNoSandbox
	}
	// The wait for the folder is inside the time a request has.
	ctx, cancel := context.WithTimeout(ctx, cloneTimeout)
	ctx, release, err := p.copies.alone(ctx, name)
	if err != nil {
		cancel()
		return nil, "", nil, err
	}
	passes := p.passDir(name)
	var pass string
	err = cmp.Or(p.touch(name), os.MkdirAll(passes, 0o700))
	if err == nil {
		pass, err = os.MkdirTemp(passes, "github-")
	}
	if err != nil {
		release()
		cancel()
		return nil, "", nil, err
	}

	return ctx, pass, func() {
		_ = guest.TakeOut(pass)
		release()
		cancel()
	}, nil
}

// gitHubURL is the address of repository.
func (p *Provider) gitHubURL(repository string) string {
	return cmp.Or(p.gitHub.base, "https://"+gitHubHost+"/") + repository + ".git"
}

// gitHubEgress is all that the step holding a sign-in reaches.
func gitHubEgress() egressRules {
	return egressRules{names: []string{gitHubHost}, pcTold: pcaddress.FromEnvironment().Set()}
}

// networkCommand is folderCommand with a way out to GitHub alone, for a step that shows no home.
func (p *Provider) networkCommand(ctx context.Context, name string, binds []string, request, answer any) error {
	if err := os.MkdirAll(p.cfg.RunnersDir, 0o700); err != nil {
		return err
	}
	// Short, as the path of a socket must be.
	dir, err := os.MkdirTemp(p.cfg.RunnersDir, "gh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	egress, err := startEgress(filepath.Join(dir, egressSocketName), gitHubEgress(), p.log.With("step", name), p.network)
	if err != nil {
		return fmt.Errorf("the way to GitHub: %w", err)
	}
	defer egress.close()

	return p.stepCommand(ctx, name, dir, append(binds, p.gitHub.binds...), request, answer)
}
