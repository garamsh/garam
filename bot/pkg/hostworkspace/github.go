package hostworkspace

import (
	"errors"
	"fmt"
	"regexp"

	v1alpha1 "github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// GitHubFetch asks for branches of a repository of GitHub's in a home (garam ADR-0506 decision 1).
type GitHubFetch struct {
	Folder     string // below the home
	Repository string // owner/name
	Branches   []string
	Token      string // the sign-in, for this one call
}

// GitHubFetched is what a fetch wrote.
type GitHubFetched struct {
	Branches      []GitHubBranch
	DefaultBranch string
}

// GitHubBranch is one branch and its commit.
type GitHubBranch struct{ Name, Commit string }

// GitHubPush asks for a branch of a repository in a home to be pushed to GitHub.
type GitHubPush struct {
	Folder     string
	Repository string
	Branch     string
	// Replaces is the commit of GitHub's branch that a forced push replaces, empty for none.
	Replaces string
	Token    string
}

// The refusals of a fetch and a push, beside v1alpha1.ErrInvalid and those of a copy.
var (
	ErrNoSandbox           = errors.New("the workspace has no sandbox of its own")
	ErrGitHubRefused       = errors.New("GitHub refused the sign-in")
	ErrGitHubNotFound      = errors.New("GitHub answers no such repository")
	ErrGitHubUnreachable   = errors.New("GitHub did not answer")
	ErrGitHubDefaultBranch = errors.New("no commit of the default branch is replaced")
	ErrGitHubPushRejected  = errors.New("GitHub did not take the push")
)

const (
	maxBranches = 100
	maxToken    = 4096
)

// gitHubRemote is what the step that holds a sign-in reaches: GitHub, or a test's repository shown to
// it by binds.
type gitHubRemote struct {
	base  string // what `owner/name.git` follows
	binds []string
}

// repositoryName is `owner/name` as GitHub writes one: neither part begins with a hyphen or is a dot
// folder, so the address made of it is that repository's and no other's.
var repositoryName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_][A-Za-z0-9._-]{0,99}$`)

func validGitHub(repository, token string) error {
	switch {
	case !repositoryName.MatchString(repository):
		return fmt.Errorf("%w: no repository of GitHub's", v1alpha1.ErrInvalid)
	case token == "" || len(token) > maxToken:
		return fmt.Errorf("%w: no sign-in", v1alpha1.ErrInvalid)
	}

	return nil
}
